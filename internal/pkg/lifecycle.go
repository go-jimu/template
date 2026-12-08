package pkg

import (
	"context"
	"errors"
	"log/slog"

	"github.com/go-jimu/components/event/inmem"
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/lifecycle"
	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/template/internal/pkg/connectrpc"
	"github.com/go-jimu/template/internal/pkg/messagebus"
	"github.com/samber/oops"
	"go.uber.org/fx"
)

// Lifecycle runs the process's runtimes, the components that run work, in one
// lifecycle.Group: the best-effort dispatcher, the Outbox's Relay, the Kafka
// consumer, and the ConnectRPC server, in that order. One Fx hook starts the
// Group and shuts it down. List Lifecycle after every bounded-context module,
// so the handlers they subscribe are already registered.
//
// Shared resources, such as the MySQL pool, the Kafka client, and the
// TracerProvider, stay in their constructors' Fx hooks. Their constructors
// run before Lifecycle, so their hooks start before the Group and stop after
// it, and every runtime can use them until it has stopped.
//
// The Group starts the runtimes in order and rolls back the started ones when
// one fails to start:
//
//  1. The best-effort dispatcher, so the Outbox can hand it the events of the
//     first commit.
//  2. The Relay, so the records of the first requests are handed to it at
//     commit.
//  3. The entry points: the consumer, once it reached a broker, then the
//     server. A task worker or scheduler added later belongs here.
//
// Shutdown runs them in reverse, so that every running execution reaches its
// end: committed or rolled back, acknowledged or left for redelivery.
// Entry points stop taking work and finish what is running; the Relay lets its
// running records finish, and a record it does not finish stays in the
// database for the next instance; the best-effort dispatcher handles the
// follow-ups of the events already committed, and only it loses work when it
// runs out of time.
//
// A runtime that stops serving on its own, such as a server whose accept loop
// fails, shuts the process down.
var Lifecycle = fx.Module(
	"internal.lifecycle",
	fx.Invoke(func(
		fxLifecycle fx.Lifecycle,
		shutdowner fx.Shutdowner,
		logger *slog.Logger,
		bestEffort *inmem.Dispatcher,
		relay *outbox.Outbox,
		consuming messagebus.Consuming,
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
		if err := errors.Join(
			group.Add("eventbus", bestEffort),
			group.AddRunner("outbox", relay,
				// Run's ctx carries values only: Shutdown stops the Relay.
				lifecycle.WithRunContext(func() context.Context {
					return logging.NewContext(context.Background(), relayLogger)
				})),
			group.Add("messagebus.kafka", consuming.Service),
			group.Add("connectrpc", serving.Service),
		); err != nil {
			return err
		}
		fxLifecycle.Append(fx.StartStopHook(group.Start, group.Shutdown))
		return nil
	}),
)
