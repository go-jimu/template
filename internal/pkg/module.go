// Package pkg composes the process's shared runtime: Module provides the
// shared resources and runtimes that bounded contexts depend on, and Lifecycle
// runs the runtimes.
package pkg

import (
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/template/internal/pkg/connectrpc"
	"github.com/go-jimu/template/internal/pkg/database"
	"github.com/go-jimu/template/internal/pkg/eventbus"
	"github.com/go-jimu/template/internal/pkg/idempotency"
	"github.com/go-jimu/template/internal/pkg/messagebus"
	"github.com/go-jimu/template/internal/pkg/task"
	"github.com/go-jimu/template/internal/pkg/telemetry"
	"go.uber.org/fx"
)

// Module provides the shared resources and runtimes. Lifecycle runs the
// runtimes.
var Module = fx.Module(
	"internal.pkg",
	fx.Provide(telemetry.NewTracerProvider),
	fx.Provide(telemetry.NewObserver),
	fx.Provide(connectrpc.NewServer),
	fx.Provide(database.NewMySQLDriver),
	fx.Provide(database.NewDB),
	fx.Provide(database.NewTransactor),
	fx.Provide(eventbus.NewBestEffort),
	fx.Provide(outbox.NewRegistry),
	fx.Provide(eventbus.NewOutbox),
	fx.Provide(idempotency.NewGuard),
	fx.Provide(messagebus.NewKafka),
	fx.Provide(messagebus.NewInbox),
	fx.Provide(task.NewTask),
)
