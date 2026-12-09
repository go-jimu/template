// Package pkg composes the process's shared runtime: Module provides what every
// service has, each capability package (outbox, idempotency, messagebus, task)
// provides its own Module, and Lifecycle runs the runtimes they contribute.
package pkg

import (
	"github.com/go-jimu/components/event/inmem"
	"github.com/go-jimu/template/internal/pkg/connectrpc"
	"github.com/go-jimu/template/internal/pkg/database"
	"github.com/go-jimu/template/internal/pkg/eventbus"
	"github.com/go-jimu/template/internal/pkg/telemetry"
	"go.uber.org/fx"
)

// Module provides telemetry, the ConnectRPC server, MySQL with its Transactor,
// and the Domain Event dispatchers.
var Module = fx.Module(
	"internal.pkg",
	fx.Provide(telemetry.NewTracerProvider),
	fx.Provide(telemetry.NewObserver),
	fx.Provide(connectrpc.NewServer),
	fx.Provide(database.NewMySQLDriver),
	fx.Provide(database.NewDB),
	fx.Provide(database.NewTransactor),
	fx.Provide(eventbus.NewBestEffort),
	fx.Provide(eventbus.NewDispatcher),
	Contribute(func(bestEffort *inmem.Dispatcher) Runtime {
		return Runtime{Name: "eventbus", Stage: StageDispatch, Service: bestEffort}
	}),
	Contribute(func(serving connectrpc.Serving) Runtime {
		return Runtime{Name: "connectrpc", Stage: StageServe, Service: serving.Service}
	}),
)
