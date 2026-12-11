package telemetry

import "go.uber.org/fx"

// Module provides the tracer provider and the observer the other runtime
// modules report through.
var Module = fx.Module(
	"internal.telemetry",
	fx.Provide(NewTracerProvider),
	fx.Provide(NewObserver),
)
