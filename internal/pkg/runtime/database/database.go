// Package database opens the business PostgreSQL database: the shared pgx
// connection pool, traced, and the go-jimu transaction DB and Manager over it.
//
// It is the service's one transactional database: a use case commits its
// Aggregates, the outbox, the idempotency records and the inbox in one local
// transaction, which one database alone gives. So the service uses the
// go-jimu transaction adapter of PostgreSQL alone, transaction/pgx, and
// migrations/postgresql holds its schema. A store with no transaction
// adapter, such as an analytics database, may sit beside it.
//
// The schema is migrations/<db>/schema.sql with its reviewed patches, applied
// by the migration step: every data object field maps a column of its table
// there, and each contrib store's table matches the store's Schema(). The
// stores' CreateTable serves tests and test support packages only, since it
// would alter the database outside that schema.
//
// Repositories write SQL and run each statement on the Executor of
// DB.Session, which joins the use case's transaction. PostgreSQL aborts a
// transaction when one of its statements fails, so a repository returns a
// failed statement's error, and an insert that may meet an existing key uses
// INSERT ... ON CONFLICT and reads the rows affected.
//
// Times are TIMESTAMPTZ columns and time.Time fields; PostgreSQL keeps
// microseconds, and a scanned time is in the local time zone.
//
// Every connection sets its session. The time zone is UTC, so SQL that casts
// a TIMESTAMPTZ, such as created_at::date, computes UTC days on any server.
// idle-in-transaction-timeout ends a session whose transaction waits that
// long for its next statement, which frees its row locks and lets vacuum go
// on. statement-timeout ends a statement that runs that long: ctx ends a
// statement at the caller's deadline, and this is the backstop for a path
// without one, so it stays above handler-timeout. lock_timeout stays unset:
// a schema patch sets it for its own DDL. The three travel as startup
// parameters, which override the defaults of the server, the database and the
// role. A pooler in transaction mode, such as PgBouncer, refuses a startup
// parameter it does not track: have it track the two timeouts, or have it
// ignore them and set them with ALTER ROLE ... SET.
//
// The pool stays open on stop: PostgreSQL rolls back any transaction still
// open when the process exits, so closing the pool would only wait on, or
// close under, work still draining.
//
// Tracing: the pool makes one client span per statement, batch, copy, and
// connect, and one per prepare under its statement's span, holding the SQL
// text with placeholders and never argument values or the user name, which
// are personal data or credentials; a transaction's BEGIN, COMMIT, and
// ROLLBACK are statements. A span starts only under a recording caller span
// (an RPC, a Message Handler, an Event Handler run), so the startup ping and
// the Relay's polling start no one-span traces;
// TestPostgreSQLTracesStatementsUnderCallerSpan holds both.
package database

import (
	"context"
	"log/slog"
	"maps"
	"net"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/go-jimu/components/transaction"
	jimupgx "github.com/go-jimu/contrib/transaction/pgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/samber/oops"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
)

// Option configures the PostgreSQL connection pool; durations use Go syntax.
type Option struct {
	Host     string `json:"host" yaml:"host" toml:"host"`
	Port     int    `json:"port,string" yaml:"port" toml:"port"`
	User     string `json:"user" yaml:"user" toml:"user"`
	Password string `json:"password" yaml:"password" toml:"password"`
	Database string `json:"database" yaml:"database" toml:"database"`
	// SSLMode is libpq's sslmode: disable, allow, prefer, require, verify-ca
	// or verify-full.
	SSLMode     string `json:"ssl-mode" yaml:"ssl-mode" toml:"ssl-mode"`
	MaxConns    int    `json:"max-conns" yaml:"max-conns" toml:"max-conns"`
	MinConns    int    `json:"min-conns" yaml:"min-conns" toml:"min-conns"`
	MaxIdleTime string `json:"max-idle-time" yaml:"max-idle-time" toml:"max-idle-time"`
	MaxLifetime string `json:"max-lifetime" yaml:"max-lifetime" toml:"max-lifetime"`
	// IdleInTransactionTimeout and StatementTimeout are whole milliseconds; 0
	// turns one off.
	IdleInTransactionTimeout string `json:"idle-in-transaction-timeout" yaml:"idle-in-transaction-timeout" toml:"idle-in-transaction-timeout"`
	StatementTimeout         string `json:"statement-timeout" yaml:"statement-timeout" toml:"statement-timeout"`
}

var sslModes = []string{"disable", "allow", "prefer", "require", "verify-ca", "verify-full"}

// Validate checks the option before NewPool opens the pool.
func (o Option) Validate() error {
	if o.Host == "" {
		return oops.New("postgresql host is required")
	}
	if o.Port < 1 || o.Port > 65535 {
		return oops.Errorf("postgresql port %d is outside 1..65535", o.Port)
	}
	if o.User == "" {
		return oops.New("postgresql user is required")
	}
	if o.Database == "" {
		return oops.New("postgresql database is required")
	}
	if !slices.Contains(sslModes, o.SSLMode) {
		return oops.Errorf("postgresql ssl-mode %q is none of %v", o.SSLMode, sslModes)
	}
	if o.MaxConns < 1 {
		return oops.New("postgresql max-conns must be positive")
	}
	if o.MinConns < 0 || o.MinConns > o.MaxConns {
		return oops.New("postgresql min-conns must be within 0..max-conns")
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
	if _, err := sessionTimeout("idle-in-transaction-timeout", o.IdleInTransactionTimeout); err != nil {
		return err
	}
	if _, err := sessionTimeout("statement-timeout", o.StatementTimeout); err != nil {
		return err
	}
	return nil
}

// sessionTimeout returns value, a Go duration, as the milliseconds PostgreSQL
// reads, refusing one that is negative or not whole milliseconds.
func sessionTimeout(option, value string) (string, error) {
	errs := oops.With("option", option).With("value", value)
	timeout, err := time.ParseDuration(value)
	if err != nil {
		return "", errs.Wrap(err)
	}
	if timeout < 0 || timeout%time.Millisecond != 0 {
		return "", errs.Errorf("postgresql %s must be whole milliseconds, 0 or more", option)
	}
	return strconv.FormatInt(timeout.Milliseconds(), 10), nil
}

// ConnString returns the option's connection URL, which escapes the user,
// password, and database.
func (o Option) ConnString() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(o.User, o.Password),
		Host:     net.JoinHostPort(o.Host, strconv.Itoa(o.Port)),
		Path:     "/" + o.Database,
		RawQuery: url.Values{"sslmode": {o.SSLMode}}.Encode(),
	}
	return u.String()
}

// sessionParams returns the runtime parameters every connection starts with.
func (o Option) sessionParams() (map[string]string, error) {
	idleInTransaction, err := sessionTimeout("idle-in-transaction-timeout", o.IdleInTransactionTimeout)
	if err != nil {
		return nil, err
	}
	statement, err := sessionTimeout("statement-timeout", o.StatementTimeout)
	if err != nil {
		return nil, err
	}
	return map[string]string{
		"timezone":                            "UTC",
		"idle_in_transaction_session_timeout": idleInTransaction,
		"statement_timeout":                   statement,
	}, nil
}

// NewPool creates the shared connection pool, traced with tracerProvider, and
// pings it on start.
func NewPool(
	lifecycle fx.Lifecycle,
	option Option,
	logger *slog.Logger,
	tracerProvider trace.TracerProvider,
) (*pgxpool.Pool, error) {
	if err := option.Validate(); err != nil {
		return nil, err
	}
	errs := oops.With("host", option.Host).With("database", option.Database)
	config, err := pgxpool.ParseConfig(option.ConnString())
	if err != nil {
		return nil, errs.Wrap(err)
	}
	maxIdleTime, err := time.ParseDuration(option.MaxIdleTime)
	if err != nil {
		return nil, oops.With("option", "max-idle-time").
			With("value", option.MaxIdleTime).
			Wrap(err)
	}
	maxLifetime, err := time.ParseDuration(option.MaxLifetime)
	if err != nil {
		return nil, oops.With("option", "max-lifetime").
			With("value", option.MaxLifetime).
			Wrap(err)
	}
	params, err := option.sessionParams()
	if err != nil {
		return nil, err
	}
	maps.Copy(config.ConnConfig.RuntimeParams, params)
	config.MaxConns = int32(option.MaxConns)
	config.MinConns = int32(option.MinConns)
	config.MaxConnIdleTime = maxIdleTime
	config.MaxConnLifetime = maxLifetime
	config.ConnConfig.Tracer = tracer(tracerProvider)

	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return nil, errs.Wrap(err)
	}
	lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			pingContext, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			if err := pool.Ping(pingContext); err != nil {
				pool.Close()
				return errs.With("port", option.Port).Wrap(err)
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
func NewDB(pool *pgxpool.Pool) (*jimupgx.DB, error) {
	return jimupgx.New(pool)
}

// NewTransactor returns db's transaction Manager, whose Within use cases run
// their writes in.
func NewTransactor(db *jimupgx.DB) transaction.Transactor {
	return db.Manager()
}
