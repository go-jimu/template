package database

import (
	"github.com/exaring/otelpgx"
	"go.opentelemetry.io/otel/trace"
)

// tracer returns the pool's pgx tracer; see "Tracing" in the package doc.
func tracer(tracerProvider trace.TracerProvider) *otelpgx.Tracer {
	return otelpgx.NewTracer(
		otelpgx.WithTracerProvider(tracerProvider),
		otelpgx.WithQuerySpanNamePrefix(),
		otelpgx.WithDisableAcquireTracer(),
		otelpgx.WithDisableConnectionDetailsInAttributes(),
	)
}
