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

// Lifecycle runs the process's runtimes, the components that run work, in one
// lifecycle.Group that one Fx hook starts and shuts down. List it after every
// bounded-context module, so their handlers are bound before the runtimes
// start.
//
// The Group starts the runtimes in this order, and shuts the started ones down
// in reverse when one fails to start:
//
//  1. The best-effort dispatcher, so the Outbox can hand it the events of the
//     first commit.
//  2. The Relay, so the records of the first requests are handed to it at
//     commit.
//  3. The purge loops of the idempotency Guard and the Inbox.
//  4. The entry points: the Kafka consumer, once it reached a broker, the task
//     worker, once it reached Redis, then the ConnectRPC server. A task
//     scheduler added later belongs here.
//
// Shutdown runs them in reverse and lets each finish its running work: a
// record or message left unfinished stays for the next instance or
// redelivery, and only the best-effort dispatcher loses work when time runs
// out. A runtime that stops serving on its own shuts the process down.
//
// Shared resources, such as the MySQL pool, the Kafka client, the task
// client, and the TracerProvider, stay in their constructors' Fx hooks, which start before
// the Group and stop after it. The Group and the Fx hooks share one deadline,
// fx.StopTimeout, so their timeouts add up; see "Shutdown" in README.md.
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
				// Run's ctx carries values only: Shutdown stops the Relay.
				lifecycle.WithRunContext(func() context.Context {
					return logging.NewContext(context.Background(), relayLogger)
				})),
			group.AddRunner("idempotency", guard,
				// Run's ctx carries values only: Shutdown stops the purge loop.
				lifecycle.WithRunContext(func() context.Context {
					return logging.NewContext(context.Background(), guardLogger)
				})),
			group.AddRunner("inbox", messages,
				// Run's ctx carries values only: Shutdown stops the purge loop.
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
