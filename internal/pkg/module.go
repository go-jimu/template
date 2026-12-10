// Package pkg composes the process's shared runtime: Module provides what every
// service has, each capability package under internal/pkg provides its own
// Module, and Lifecycle runs the runtimes they contribute.
package pkg

import (
	"github.com/go-jimu/components/event/inmem"
	"github.com/go-jimu/template/internal/pkg/connectrpc"
	"github.com/go-jimu/template/internal/pkg/database"
	"github.com/go-jimu/template/internal/pkg/eventbus"
	"github.com/go-jimu/template/internal/pkg/telemetry"
	"go.uber.org/fx"
)

// Module composes the runtime modules every service has (telemetry, the
// ConnectRPC server, the database with its Transactor, and the Domain Event
// dispatchers) and runs the event bus and the server in Lifecycle.
var Module = fx.Module(
	"internal.pkg",
	telemetry.Module,
	connectrpc.Module,
	database.Module,
	eventbus.Module,
	Contribute(func(bestEffort *inmem.Dispatcher) Runtime {
		return Runtime{Name: "eventbus", Stage: StageDispatch, Service: bestEffort}
	}),
	Contribute(func(serving connectrpc.Serving) Runtime {
		return Runtime{Name: "connectrpc", Stage: StageServe, Service: serving.Service}
	}),
)
