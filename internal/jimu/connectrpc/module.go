package connectrpc

import "go.uber.org/fx"

// Module provides the ConnectRPC server; jimu.Module runs it in jimu.Lifecycle.
var Module = fx.Module(
	"internal.connectrpc",
	fx.Provide(NewServer),
)
