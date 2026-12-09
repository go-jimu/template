// Package telemetry starts OpenTelemetry tracing for the process: W3C trace
// context propagation, and a TracerProvider that always creates trace and
// span IDs but exports spans only when an OTLP endpoint is configured. The
// trace ID correlates logs across RPCs, Domain Events, Kafka, tasks, and
// services; there is no separate request ID.
//
// Configuration is the standard OpenTelemetry environment:
// OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES name the service and win
// over the default name, OTEL_TRACES_SAMPLER picks the sampler (parent-based
// always-on by default), and OTEL_EXPORTER_OTLP_ENDPOINT or
// OTEL_EXPORTER_OTLP_TRACES_ENDPOINT turns on export over OTLP/HTTP.
//
// The TracerProvider is also the OpenTelemetry global; components that trace
// take it as a dependency, so it shuts down after them.
package telemetry

import (
	"context"
	"os"

	"github.com/go-jimu/components/observe"
	otelobs "github.com/go-jimu/contrib/observe/otel"
	"github.com/samber/oops"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
)

// defaultServiceName names the service when OTEL_SERVICE_NAME is not set.
const defaultServiceName = "go-jimu-template"

// Propagator is the W3C trace context propagation every adapter uses.
var Propagator propagation.TextMapPropagator = propagation.TraceContext{}

// ObservePropagator is Propagator for the go-jimu runtimes, which carry a
// request's trace context to later Event, Message, and Task Handler runs.
var ObservePropagator observe.Propagator = otelobs.NewPropagator(Propagator)

// NewObserver returns the go-jimu runtimes' observe.Observer, which records one
// span per Event, Message, or Task Handler run.
func NewObserver(tracerProvider trace.TracerProvider) observe.Observer {
	return otelobs.NewTraceObserver(tracerProvider)
}

// NewTracerProvider creates the process TracerProvider and flushes it in its
// stop hook.
func NewTracerProvider(lifecycle fx.Lifecycle) (trace.TracerProvider, error) {
	ctx := context.Background()
	res, err := resource.New(ctx,
		resource.WithAttributes(attribute.String("service.name", defaultServiceName)),
		resource.WithFromEnv(),
		resource.WithTelemetrySDK(),
	)
	if err != nil {
		return nil, oops.With("operation", "telemetry.resource").Wrap(err)
	}
	options := []sdktrace.TracerProviderOption{sdktrace.WithResource(res)}
	if exporting() {
		exporter, err := otlptracehttp.New(ctx)
		if err != nil {
			return nil, oops.With("operation", "telemetry.exporter").Wrap(err)
		}
		options = append(options, sdktrace.WithBatcher(exporter))
	}
	provider := sdktrace.NewTracerProvider(options...)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(Propagator)
	lifecycle.Append(fx.StopHook(provider.Shutdown))
	return provider, nil
}

func exporting() bool {
	return os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" ||
		os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != ""
}
