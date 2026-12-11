package eventbus

import "go.uber.org/fx"

// Module provides the best-effort and must-run Domain Event dispatchers;
// jimu.Module runs the best-effort one in jimu.Lifecycle.
var Module = fx.Module(
	"internal.eventbus",
	fx.Provide(NewBestEffort),
	fx.Provide(NewDispatcher),
)
