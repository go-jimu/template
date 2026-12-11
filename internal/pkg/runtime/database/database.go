// Package database opens the business MySQL database: the shared xorm
// engine over a traced connection pool, the go-jimu transaction Manager over
// it, and the column types of its tables.
//
// It is the service's one transactional database: a use case commits its
// Aggregates, the outbox, the idempotency records and the inbox in one local
// transaction, which one database alone gives. So the service uses the
// go-jimu transaction adapters of MySQL alone, transaction/xorm and
// transaction/mysql, and migrations/mysql holds its schema. A store with no
// transaction adapter, such as an analytics database, may sit beside it.
//
// The schema is migrations/<db>/schema.sql with its reviewed patches, applied
// by the migration step: every data object field maps a column of its table
// there, each contrib store's table matches the store's Schema(), and xorm's
// Sync, Sync2, SyncWithOptions, CreateTables and CreateTable serve tests and
// test support packages only, since they would alter the database outside
// that schema.
//
// The engine stays open on stop: MySQL rolls back any transaction still open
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
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/XSAM/otelsql"
	"github.com/go-jimu/components/transaction"
	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/go-sql-driver/mysql"
	"github.com/samber/oops"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"xorm.io/xorm"
	"xorm.io/xorm/core"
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

// Validate checks the option before NewMySQLDriver opens the engine.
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

// NewMySQLDriver creates the shared xorm engine over a pool traced with
// tracerProvider and pings it on start.
func NewMySQLDriver(
	lifecycle fx.Lifecycle,
	option Option,
	logger *slog.Logger,
	tracerProvider trace.TracerProvider,
) (*xorm.Engine, error) {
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
	engine, err := xorm.NewEngineWithDB("mysql", dsn, core.FromDB(pool))
	if err != nil {
		_ = pool.Close()
		return nil, oops.With("host", option.Host).
			With("database", option.Database).
			Wrap(err)
	}
	engine.SetLogger(NewXormSlog(logger))
	engine.ShowSQL(false)
	engine.SetMaxIdleConns(option.MaxIdleConns)
	engine.SetMaxOpenConns(option.MaxOpenConns)

	maxIdleTime, err := time.ParseDuration(option.MaxIdleTime)
	if err != nil {
		_ = engine.Close()
		return nil, oops.With("option", "max-idle-time").
			With("value", option.MaxIdleTime).
			Wrap(err)
	}
	maxLifetime, err := time.ParseDuration(option.MaxLifetime)
	if err != nil {
		_ = engine.Close()
		return nil, oops.With("option", "max-lifetime").
			With("value", option.MaxLifetime).
			Wrap(err)
	}
	engine.SetConnMaxIdleTime(maxIdleTime)
	engine.SetConnMaxLifetime(maxLifetime)

	lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			pingContext, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			if err := engine.PingContext(pingContext); err != nil {
				_ = engine.Close()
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
	return engine, nil
}

// NewDB wraps the engine so repositories take their session from DB.Session and
// write in the use case's transaction.
func NewDB(engine *xorm.Engine) (*jimuxorm.DB, error) {
	return jimuxorm.New(engine)
}

// NewTransactor returns db's transaction Manager, whose Within use cases run
// their writes in.
func NewTransactor(db *jimuxorm.DB) transaction.Transactor {
	return db.Manager()
}
