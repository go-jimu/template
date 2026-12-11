package database

import (
	"context"
	"database/sql/driver"

	"github.com/XSAM/otelsql"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.opentelemetry.io/otel/trace"
)

// tracing returns the pool's otelsql options; see "Tracing" in the package doc.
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

// traced reports whether a call runs under a caller span and is not a
// connection-level statement the driver declines.
func traced(ctx context.Context, method otelsql.Method, _ string, args []driver.NamedValue) bool {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return false
	}
	declined := len(args) > 0 &&
		(method == otelsql.MethodConnQuery || method == otelsql.MethodConnExec)
	return !declined
}
