//go:build integration

package database

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx/fxtest"
)

// Every connection runs in UTC with the option's timeouts, over a role whose
// defaults say otherwise, and PostgreSQL enforces both timeouts.
func TestPostgreSQLSessionSettings(t *testing.T) {
	ctx := context.Background()
	container, err := postgres.Run(ctx, "postgres:18-alpine",
		postgres.WithDatabase("jimu"),
		postgres.WithUsername("jimu"),
		postgres.WithPassword("jimu"),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	host, err := container.Host(ctx)
	if err != nil {
		t.Fatal(err)
	}
	port, err := container.MappedPort(ctx, "5432/tcp")
	if err != nil {
		t.Fatal(err)
	}

	lifecycle := fxtest.NewLifecycle(t)
	pool, err := NewPool(lifecycle, Option{
		Host: host, Port: int(port.Num()), User: "jimu", Password: "jimu", Database: "jimu", SSLMode: "disable",
		MaxConns: 2, MinConns: 0, MaxIdleTime: "1m", MaxLifetime: "1m",
		IdleInTransactionTimeout: "500ms", StatementTimeout: "200ms",
	}, slog.New(slog.DiscardHandler), noop.NewTracerProvider())
	if err != nil {
		t.Fatal(err)
	}
	lifecycle.RequireStart()
	t.Cleanup(pool.Close)

	for _, statement := range []string{
		`ALTER ROLE jimu SET timezone = 'Asia/Shanghai'`,
		`ALTER ROLE jimu SET idle_in_transaction_session_timeout = '1h'`,
		`ALTER ROLE jimu SET statement_timeout = '1h'`,
	} {
		if _, err = pool.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	pool.Reset()

	for parameter, want := range map[string]string{
		"timezone":                            "UTC",
		"idle_in_transaction_session_timeout": "500ms",
		"statement_timeout":                   "200ms",
	} {
		var got string
		if err = pool.QueryRow(ctx, "SELECT current_setting($1)", parameter).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s = %q, want %q", parameter, got, want)
		}
	}

	var timeout *pgconn.PgError
	if _, err = pool.Exec(ctx, "SELECT pg_sleep(5)"); !errors.As(err, &timeout) || timeout.Code != "57014" {
		t.Errorf("a statement past statement-timeout: err = %v, want SQLSTATE 57014", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, "SELECT 1"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if _, err = tx.Exec(ctx, "SELECT 1"); err == nil {
		t.Error("a transaction idle past idle-in-transaction-timeout still runs statements")
	}
}
