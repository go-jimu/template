//go:build integration

package database

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mysql"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.uber.org/fx/fxtest"
)

// Intent: statements traced through the engine join the caller's trace as
// children of its span, transaction steps included, with the SQL text but
// never an argument value; a statement with arguments shows as prepare and
// statement execution, without the empty span of the connection attempt the
// driver declines; statements with no span in their ctx, the startup ping
// included, record nothing.
func TestMySQLTracesStatementsUnderCallerSpan(t *testing.T) {
	ctx := context.Background()
	container, err := mysql.Run(ctx, "mysql:8.4",
		mysql.WithDatabase("jimu"),
		mysql.WithUsername("jimu"),
		mysql.WithPassword("jimu"),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	host, err := container.Host(ctx)
	if err != nil {
		t.Fatal(err)
	}
	port, err := container.MappedPort(ctx, "3306/tcp")
	if err != nil {
		t.Fatal(err)
	}

	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	lifecycle := fxtest.NewLifecycle(t)
	engine, err := NewMySQLDriver(lifecycle, Option{
		Host: host, Port: int(port.Num()), User: "jimu", Password: "jimu", Database: "jimu",
		MaxOpenConns: 2, MaxIdleConns: 2, MaxIdleTime: "1m", MaxLifetime: "1m",
	}, slog.New(slog.DiscardHandler), provider)
	if err != nil {
		t.Fatal(err)
	}
	lifecycle.RequireStart()
	t.Cleanup(func() { _ = engine.Close() })

	const secret = "argument-value-never-recorded"
	if _, err = engine.Context(ctx).QueryString("SELECT ?", secret); err != nil {
		t.Fatal(err)
	}
	if ended := recorder.Ended(); len(ended) != 0 {
		t.Fatalf("statements without a caller span recorded %d spans, first %q", len(ended), ended[0].Name())
	}

	callerCtx, caller := provider.Tracer("test").Start(ctx, "caller")
	if _, err = engine.Context(callerCtx).QueryString("SELECT ?", secret); err != nil {
		t.Fatal(err)
	}
	db, err := NewDB(engine)
	if err != nil {
		t.Fatal(err)
	}
	err = NewTransactor(db).Within(callerCtx, func(ctx context.Context) error {
		session, err := db.Session(ctx)
		if err != nil {
			return err
		}
		_, err = session.Exec("DO ?", secret)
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
		if span.Parent().SpanID() != caller.SpanContext().SpanID() {
			t.Errorf("span %q has parent %s, want the caller span", span.Name(), span.Parent().SpanID())
		}
		for _, attribute := range span.Attributes() {
			if strings.Contains(attribute.Value.Emit(), secret) {
				t.Errorf("span %q records the argument value in %s", span.Name(), attribute.Key)
			}
			if attribute.Key == "db.query.text" {
				queries[attribute.Value.AsString()] = true
			}
		}
	}
	want := []string{"sql.conn.prepare", "sql.stmt.query", "sql.conn.begin_tx", "sql.stmt.exec", "sql.tx.commit"}
	for _, name := range want {
		if !names[name] {
			t.Errorf("no %q span among %v", name, names)
		}
	}
	if len(names) != len(want) {
		t.Errorf("span names = %v, want exactly %v", names, want)
	}
	for _, query := range []string{"SELECT ?", "DO ?"} {
		if !queries[query] {
			t.Errorf("no span holds db.query.text %q among %v", query, queries)
		}
	}
}
