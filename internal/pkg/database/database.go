// Package database opens the business MySQL database: the shared xorm
// engine over a traced connection pool, the go-jimu transaction Manager over
// it, and the column types of its tables.
package database

import (
	"context"
	"errors"
	"fmt"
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

// Option configures the MySQL connection pool. MaxIdleTime and MaxLifetime
// use Go duration syntax.
type Option struct {
	Host         string `json:"host" yaml:"host" toml:"host"`
	Port         int    `json:"port,string" yaml:"port" toml:"port"`
	User         string `json:"user" yaml:"user" toml:"user"`
	Password     string `json:"password" yaml:"password" toml:"password"`
	Database     string `json:"database" yaml:"database" toml:"database"`
	MaxOpenConns int    `json:"max_open_conns" yaml:"max_open_conns" toml:"max_open_conns"`
	MaxIdleConns int    `json:"max_idle_conns" yaml:"max_idle_conns" toml:"max_idle_conns"`
	MaxIdleTime  string `json:"max_idle_time" yaml:"max_idle_time" toml:"max_idle_time"`
	MaxLifetime  string `json:"max_lifetime" yaml:"max_lifetime" toml:"max_lifetime"`
}

// Validate checks the option before NewMySQLDriver opens the engine.
func (o Option) Validate() error {
	if o.Host == "" {
		return errors.New("mysql host is required")
	}
	if o.Port < 1 || o.Port > 65535 {
		return fmt.Errorf("mysql port %d is outside 1..65535", o.Port)
	}
	if o.User == "" {
		return errors.New("mysql user is required")
	}
	if strings.Contains(o.User, ":") {
		// The DSN separates user from password at the first colon.
		return errors.New("mysql user cannot contain ':'")
	}
	if o.Database == "" {
		return errors.New("mysql database is required")
	}
	if o.MaxOpenConns < 0 || o.MaxIdleConns < 0 {
		return errors.New("mysql connection limits cannot be negative")
	}
	if o.MaxOpenConns > 0 && o.MaxIdleConns > o.MaxOpenConns {
		return errors.New("mysql max_idle_conns cannot exceed max_open_conns")
	}
	if _, err := time.ParseDuration(o.MaxIdleTime); err != nil {
		return oops.With("option", "max_idle_time").
			With("value", o.MaxIdleTime).
			Wrap(err)
	}
	if _, err := time.ParseDuration(o.MaxLifetime); err != nil {
		return oops.With("option", "max_lifetime").
			With("value", o.MaxLifetime).
			Wrap(err)
	}
	return nil
}

// DSN returns the go-sql-driver/mysql data source name of the option. The
// driver's Config formats it, so an IPv6 host is bracketed and the user,
// password, and database name keep their exact values.
func (o Option) DSN() string {
	cfg := mysql.NewConfig()
	cfg.User = o.User
	cfg.Passwd = o.Password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(o.Host, strconv.Itoa(o.Port))
	cfg.DBName = o.Database
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	// Charset only records the connection charset; it cannot fail.
	_ = cfg.Apply(mysql.Charset("utf8mb4", ""))
	return cfg.FormatDSN()
}

// NewMySQLDriver creates the shared xorm engine and pings it on start. Its
// pool traces statements with tracerProvider; see tracing. It leaves the engine open on stop: MySQL rolls back a transaction still open
// when the process exits, so closing the pool adds no guarantee to running
// work, only the risk of closing it under work still draining (database/sql:
// "It is rare to Close a DB").
func NewMySQLDriver(
	lifecycle fx.Lifecycle,
	option Option,
	logger *slog.Logger,
	tracerProvider trace.TracerProvider,
) (*xorm.Engine, error) {
	if err := option.Validate(); err != nil {
		return nil, err
	}
	pool, err := otelsql.Open("mysql", option.DSN(), tracing(tracerProvider)...)
	if err != nil {
		return nil, oops.With("host", option.Host).
			With("database", option.Database).
			Wrap(err)
	}
	engine, err := xorm.NewEngineWithDB("mysql", option.DSN(), core.FromDB(pool))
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
		return nil, oops.With("option", "max_idle_time").
			With("value", option.MaxIdleTime).
			Wrap(err)
	}
	maxLifetime, err := time.ParseDuration(option.MaxLifetime)
	if err != nil {
		_ = engine.Close()
		return nil, oops.With("option", "max_lifetime").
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

// NewDB wraps the engine for go-jimu transactions: repositories take their
// session from DB.Session, so they write in the use case's transaction.
func NewDB(engine *xorm.Engine) (*jimuxorm.DB, error) {
	return jimuxorm.New(engine)
}

// NewTransactor returns the transaction Manager of db, whose Within use cases
// run their writes in.
func NewTransactor(db *jimuxorm.DB) transaction.Transactor {
	return db.Manager()
}
