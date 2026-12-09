package database

import (
	"context"
	"database/sql/driver"

	"github.com/XSAM/otelsql"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.opentelemetry.io/otel/trace"
)

// tracing makes the database pool trace its statements: one client span per
// statement, prepare, transaction begin, commit, and rollback, named after the
// database/sql call, such as "sql.stmt.exec", and holding the SQL text with
// its placeholders. Argument values are never recorded: they carry personal
// data such as email addresses and password hashes.
//
// A span starts only under the span of the ctx it runs in, the RPC, Message
// Handler, or Domain Event handler run that issued the statement. Statements
// with no span in their ctx, such as the startup ping and the Outbox Relay's
// polling, would each start a trace of their own, a steady stream of
// one-span traces that correlate with nothing; their failures still surface
// as errors and logs.
//
// A statement with arguments shows as "sql.conn.prepare" and then
// "sql.stmt.query" or "sql.stmt.exec": DSN leaves interpolateParams off, so
// the driver declines such a statement on the connection with driver.ErrSkip
// at once, and database/sql prepares it instead. The declined attempt would
// be an empty "sql.conn.query" or "sql.conn.exec" span, so none is made;
// turning interpolateParams on would move every such statement to the
// connection path and leave it untraced, which
// TestMySQLTracesStatementsUnderCallerSpan catches. No span is made for
// iterating result rows, nor for database/sql resetting a pooled connection,
// which runs without the caller's ctx.
func tracing(tracerProvider trace.TracerProvider) []otelsql.Option {
	return []otelsql.Option{
		otelsql.WithTracerProvider(tracerProvider),
		otelsql.WithAttributes(semconv.DBSystemNameMySQL),
		otelsql.WithSpanOptions(otelsql.SpanOptions{
			DisableErrSkip:       true,
			OmitConnResetSession: true,
			OmitRows:             true,
			SpanFilter:           traced,
		}),
	}
}

// traced reports whether a call gets a span: it must run under a caller span,
// and must not be a connection-level statement with arguments, which the
// driver declines; see tracing.
func traced(ctx context.Context, method otelsql.Method, _ string, args []driver.NamedValue) bool {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return false
	}
	declined := len(args) > 0 &&
		(method == otelsql.MethodConnQuery || method == otelsql.MethodConnExec)
	return !declined
}
