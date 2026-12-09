package connectrpc

import "go.uber.org/fx"

// Module provides the ConnectRPC server; pkg.Module runs it in pkg.Lifecycle.
var Module = fx.Module(
	"internal.connectrpc",
	fx.Provide(NewServer),
)
