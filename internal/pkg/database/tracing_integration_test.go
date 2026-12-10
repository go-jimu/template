//go:build integration

package database

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.uber.org/fx/fxtest"
)

// Statements join the caller's span with their SQL text and no argument values
// or user name, and record nothing without a caller span.
func TestPostgreSQLTracesStatementsUnderCallerSpan(t *testing.T) {
	ctx := context.Background()
	container, err := postgres.Run(ctx, "postgres:18-alpine",
		postgres.WithDatabase("jimu"),
		postgres.WithUsername("jimu-tracing-user"),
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

	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	lifecycle := fxtest.NewLifecycle(t)
	const user = "jimu-tracing-user"
	pool, err := NewPool(lifecycle, Option{
		Host: host, Port: int(port.Num()), User: user, Password: "jimu", Database: "jimu", SSLMode: "disable",
		MaxConns: 2, MinConns: 0, MaxIdleTime: "1m", MaxLifetime: "1m",
		IdleInTransactionTimeout: "30s", StatementTimeout: "30s",
	}, slog.New(slog.DiscardHandler), provider)
	if err != nil {
		t.Fatal(err)
	}
	lifecycle.RequireStart()
	t.Cleanup(pool.Close)

	const secret = "argument-value-never-recorded"
	var echoed string
	if err = pool.QueryRow(ctx, "SELECT $1::text", secret).Scan(&echoed); err != nil {
		t.Fatal(err)
	}
	if ended := recorder.Ended(); len(ended) != 0 {
		t.Fatalf("statements without a caller span recorded %d spans, first %q", len(ended), ended[0].Name())
	}

	callerCtx, caller := provider.Tracer("test").Start(ctx, "caller")
	if err = pool.QueryRow(callerCtx, "SELECT $1::text", secret).Scan(&echoed); err != nil {
		t.Fatal(err)
	}
	db, err := NewDB(pool)
	if err != nil {
		t.Fatal(err)
	}
	err = NewTransactor(db).Within(callerCtx, func(ctx context.Context) error {
		session, err := db.Session(ctx)
		if err != nil {
			return err
		}
		_, err = session.Exec(ctx, "SELECT length($1::text)", secret)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	caller.End()

	names := map[string]bool{}
	queries := map[string]bool{}
	for _, span := range recorder.Ended() {
		if span.Name() == "caller" {
			continue
		}
		names[span.Name()] = true
		if span.SpanContext().TraceID() != caller.SpanContext().TraceID() || !span.Parent().IsValid() {
			t.Errorf("span %q is in trace %s under %s, want it under the caller span's trace",
				span.Name(), span.SpanContext().TraceID(), span.Parent().SpanID())
		}
		for _, attribute := range span.Attributes() {
			if value := attribute.Value.String(); strings.Contains(value, secret) || strings.Contains(value, user) {
				t.Errorf("span %q records the argument value or the user in %s", span.Name(), attribute.Key)
			}
			if attribute.Key == "db.query.text" {
				queries[attribute.Value.AsString()] = true
			}
		}
	}
	want := []string{"prepare SELECT", "query SELECT", "query BEGIN", "query COMMIT"}
	for _, name := range want {
		if !names[name] {
			t.Errorf("no %q span among %v", name, names)
		}
	}
	if len(names) != len(want) {
		t.Errorf("span names = %v, want exactly %v", names, want)
	}
	for _, query := range []string{"SELECT $1::text", "SELECT length($1::text)", "begin", "commit"} {
		if !queries[query] {
			t.Errorf("no span holds db.query.text %q among %v", query, queries)
		}
	}
}
