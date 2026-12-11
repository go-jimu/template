package connectrpc

import "go.uber.org/fx"

// Module provides the ConnectRPC server; runtime.Module runs it in runtime.Lifecycle.
var Module = fx.Module(
	"internal.connectrpc",
	fx.Provide(NewServer),
)
