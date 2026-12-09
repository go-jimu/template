package eventbus

import "go.uber.org/fx"

// Module provides the best-effort and must-run Domain Event dispatchers;
// pkg.Module runs the best-effort one in pkg.Lifecycle.
var Module = fx.Module(
	"internal.eventbus",
	fx.Provide(NewBestEffort),
	fx.Provide(NewDispatcher),
)
