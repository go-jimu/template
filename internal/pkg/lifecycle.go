package pkg

import (
	"context"
	"errors"
	"log/slog"

	"github.com/go-jimu/components/event/inmem"
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/lifecycle"
	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/template/internal/pkg/connectrpc"
	"github.com/go-jimu/template/internal/pkg/messagebus"
	"github.com/go-jimu/template/internal/pkg/task"
	"github.com/samber/oops"
	"go.uber.org/fx"
)

// Lifecycle runs the process's runtimes in one lifecycle.Group that one Fx
// hook starts and shuts down; list it after every bounded-context module, so
// handlers are bound before the runtimes start.
//
// Start order, reversed on shutdown and on a failed start:
//
//  1. The best-effort dispatcher, which the Outbox hands committed events.
//  2. The Relay.
//  3. The purge loops of the idempotency Guard and the Inbox.
//  4. The entry points: the Kafka consumer, the task worker, then the
//     ConnectRPC server.
//
// Shutdown lets each runtime finish its running work; unfinished records and
// messages wait for the next instance or redelivery, and only the best-effort
// dispatcher can lose work. A runtime that stops serving on its own shuts the
// process down. A purge loop's Run ctx carries values only; Shutdown stops it.
//
// Shared resources, such as the MySQL pool, the Kafka and task clients, and
// the TracerProvider, stay in their constructors' Fx hooks, which start
// before the Group and stop after it, within the same fx.StopTimeout; see
// "Shutdown" in README.md.
var Lifecycle = fx.Module(
	"internal.lifecycle",
	fx.Invoke(func(
		fxLifecycle fx.Lifecycle,
		shutdowner fx.Shutdowner,
		logger *slog.Logger,
		bestEffort *inmem.Dispatcher,
		relay *outbox.Outbox,
		guard *idempotency.Guard,
		messages *inbox.Inbox,
		consuming messagebus.Consuming,
		working task.Working,
		serving connectrpc.Serving,
	) error {
		group := lifecycle.NewGroup(lifecycle.WithGroupOnFatal(func(name string, err error) {
			logger.Error("shutting down: runtime stopped serving",
				slog.String("component", name), logging.Error(err))
			if shutdownErr := shutdowner.Shutdown(fx.ExitCode(1)); shutdownErr != nil {
				logger.Error("failed to request process shutdown", logging.Error(oops.Wrap(shutdownErr)))
			}
		}))
		relayLogger := logger.With(slog.String("component", "outbox"))
		guardLogger := logger.With(slog.String("component", "idempotency"))
		inboxLogger := logger.With(slog.String("component", "inbox"))
		if err := errors.Join(
			group.Add("eventbus", bestEffort),
			group.AddRunner("outbox", relay,
				lifecycle.WithRunContext(func() context.Context {
					return logging.NewContext(context.Background(), relayLogger)
				})),
			group.AddRunner("idempotency", guard,
				lifecycle.WithRunContext(func() context.Context {
					return logging.NewContext(context.Background(), guardLogger)
				})),
			group.AddRunner("inbox", messages,
				lifecycle.WithRunContext(func() context.Context {
					return logging.NewContext(context.Background(), inboxLogger)
				})),
			group.Add("messagebus.kafka", consuming.Service),
			group.Add("task", working.Service),
			group.Add("connectrpc", serving.Service),
		); err != nil {
			return err
		}
		fxLifecycle.Append(fx.StartStopHook(group.Start, group.Shutdown))
		return nil
	}),
)
