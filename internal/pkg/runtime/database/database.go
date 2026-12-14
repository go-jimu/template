// Package database opens the business MySQL database: the shared database/sql
// connection pool, traced, the go-jimu transaction DB and Manager over it, and
// the column types of its tables.
//
// It is the service's one transactional database: a use case commits its
// Aggregates, the outbox, the idempotency records and the inbox in one local
// transaction, which one database alone gives. So the service uses the
// go-jimu transaction adapter of MySQL alone, transaction/mysql, and
// migrations/mysql holds its schema. A store with no transaction adapter, such
// as an analytics database, may sit beside it.
//
// The schema is migrations/<db>/schema.sql with its reviewed patches, applied
// by the migration step: every data object field maps a column of its table
// there, and each contrib store's table matches the store's Schema(). The
// stores' CreateTable serves tests and test support packages only, since it
// would alter the database outside that schema.
//
// Repositories write SQL (and use github.com/huandu/go-sqlbuilder for dynamic
// clauses or batch statements) and run each statement on the Executor of
// DB.Session, which joins the use case's transaction.
//
// The pool stays open on stop: MySQL rolls back any transaction still open
// when the process exits, so closing the pool would only risk closing it under
// work still draining.
//
// Tracing: the pool makes one client span per statement, prepare, transaction
// begin, commit, and rollback, holding the SQL text with placeholders and never
// argument values, which carry personal data. A span starts only under a
// caller span (an RPC, a Message Handler, an Event Handler run), so the
// startup ping and the Relay's polling start no one-span traces. DSN leaves
// interpolateParams off, so a statement with arguments shows as
// "sql.conn.prepare" then "sql.stmt.query" or "sql.stmt.exec"; turning it on
// would leave such statements untraced, which
// TestMySQLTracesStatementsUnderCallerSpan catches.
package database

import (
	"context"
	"database/sql"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/XSAM/otelsql"
	"github.com/go-jimu/components/transaction"
	jimumysql "github.com/go-jimu/contrib/transaction/mysql"
	"github.com/go-sql-driver/mysql"
	"github.com/samber/oops"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
)

// Option configures the MySQL connection pool; durations use Go syntax.
type Option struct {
	Host         string `json:"host" yaml:"host" toml:"host"`
	Port         int    `json:"port,string" yaml:"port" toml:"port"`
	User         string `json:"user" yaml:"user" toml:"user"`
	Password     string `json:"password" yaml:"password" toml:"password"`
	Database     string `json:"database" yaml:"database" toml:"database"`
	MaxOpenConns int    `json:"max-open-conns" yaml:"max-open-conns" toml:"max-open-conns"`
	MaxIdleConns int    `json:"max-idle-conns" yaml:"max-idle-conns" toml:"max-idle-conns"`
	MaxIdleTime  string `json:"max-idle-time" yaml:"max-idle-time" toml:"max-idle-time"`
	MaxLifetime  string `json:"max-lifetime" yaml:"max-lifetime" toml:"max-lifetime"`
}

// Validate checks the option before NewPool opens the pool.
func (o Option) Validate() error {
	if o.Host == "" {
		return oops.New("mysql host is required")
	}
	if o.Port < 1 || o.Port > 65535 {
		return oops.Errorf("mysql port %d is outside 1..65535", o.Port)
	}
	if o.User == "" {
		return oops.New("mysql user is required")
	}
	if strings.Contains(o.User, ":") {
		return oops.New("mysql user cannot contain ':'")
	}
	if o.Database == "" {
		return oops.New("mysql database is required")
	}
	if o.MaxOpenConns < 0 || o.MaxIdleConns < 0 {
		return oops.New("mysql connection limits cannot be negative")
	}
	if o.MaxOpenConns > 0 && o.MaxIdleConns > o.MaxOpenConns {
		return oops.New("mysql max-idle-conns cannot exceed max-open-conns")
	}
	if _, err := time.ParseDuration(o.MaxIdleTime); err != nil {
		return oops.With("option", "max-idle-time").
			With("value", o.MaxIdleTime).
			Wrap(err)
	}
	if _, err := time.ParseDuration(o.MaxLifetime); err != nil {
		return oops.With("option", "max-lifetime").
			With("value", o.MaxLifetime).
			Wrap(err)
	}
	return nil
}

// DSN returns the option's go-sql-driver/mysql data source name, formatted by
// the driver's Config.
func (o Option) DSN() (string, error) {
	cfg := mysql.NewConfig()
	cfg.User = o.User
	cfg.Passwd = o.Password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(o.Host, strconv.Itoa(o.Port))
	cfg.DBName = o.Database
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	if err := cfg.Apply(mysql.Charset("utf8mb4", "")); err != nil {
		return "", oops.With("option", "charset").Wrap(err)
	}
	return cfg.FormatDSN(), nil
}

// NewPool creates the shared MySQL connection pool traced with tracerProvider
// and pings it on start.
func NewPool(
	lifecycle fx.Lifecycle,
	option Option,
	logger *slog.Logger,
	tracerProvider trace.TracerProvider,
) (*sql.DB, error) {
	if err := option.Validate(); err != nil {
		return nil, err
	}
	dsn, err := option.DSN()
	if err != nil {
		return nil, err
	}
	pool, err := otelsql.Open("mysql", dsn, tracing(tracerProvider)...)
	if err != nil {
		return nil, oops.With("host", option.Host).
			With("database", option.Database).
			Wrap(err)
	}
	pool.SetMaxIdleConns(option.MaxIdleConns)
	pool.SetMaxOpenConns(option.MaxOpenConns)

	maxIdleTime, err := time.ParseDuration(option.MaxIdleTime)
	if err != nil {
		_ = pool.Close()
		return nil, oops.With("option", "max-idle-time").
			With("value", option.MaxIdleTime).
			Wrap(err)
	}
	maxLifetime, err := time.ParseDuration(option.MaxLifetime)
	if err != nil {
		_ = pool.Close()
		return nil, oops.With("option", "max-lifetime").
			With("value", option.MaxLifetime).
			Wrap(err)
	}
	pool.SetConnMaxIdleTime(maxIdleTime)
	pool.SetConnMaxLifetime(maxLifetime)

	lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			pingContext, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			if err := pool.PingContext(pingContext); err != nil {
				_ = pool.Close()
				return oops.With("host", option.Host).
					With("port", option.Port).
					With("database", option.Database).
					Wrap(err)
			}
			logger.InfoContext(
				ctx,
				"connected to database",
				slog.String("host", option.Host),
				slog.Int("port", option.Port),
				slog.String("database", option.Database),
			)
			return nil
		},
	})
	return pool, nil
}

// NewDB wraps the pool so repositories take their Executor from DB.Session and
// write in the use case's transaction.
func NewDB(pool *sql.DB) (*jimumysql.DB, error) {
	return jimumysql.New(pool)
}

// NewTransactor returns db's transaction Manager, whose Within use cases run
// their writes in.
func NewTransactor(db *jimumysql.DB) transaction.Transactor {
	return db.Manager()
}
