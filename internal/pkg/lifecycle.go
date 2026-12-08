package pkg

import (
	"context"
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

// Lifecycle orders the process's entry points, the Outbox's Relay, and the
// best-effort dispatcher. Shutdown drains them so that every running
// execution reaches its end: committed or rolled back, acknowledged or left
// for redelivery. List it after every bounded-context module, so the handlers
// they subscribe are already registered. Fx starts hooks in order and stops
// them in reverse:
//
//  1. The best-effort dispatcher starts first, so the Outbox can hand it the
//     events of the first commit.
//  2. The Relay starts, so the records of the first requests are handed to it
//     at commit. A Relay that stops on its own shuts the process down.
//  3. Entry points stop taking work and finish what is running: the ConnectRPC
//     server reports not ready, keeps serving for the shutdown delay, then
//     drains its requests; the Kafka consumer stops fetching and lets its
//     running handlers finish and commit. A task worker or scheduler added
//     later belongs to this layer.
//  4. The Relay shuts down: it takes no new records and lets its running ones
//     finish. A record it does not finish stays in the database for the next
//     instance.
//  5. The best-effort dispatcher shuts down: it handles the follow-ups of the
//     events already committed, and only it loses work when it runs out of
//     time.
//  6. The process exits. The Kafka client closes after the Relay (its
//     constructor's hook), because must-run handlers publish through it;
//     connection pools such as MySQL are not closed.
var Lifecycle = fx.Module(
	"internal.lifecycle",
	fx.Invoke(func(
		fxLifecycle fx.Lifecycle,
		shutdowner fx.Shutdowner,
		bestEffort *inmem.Dispatcher,
		relay *outbox.Outbox,
		logger *slog.Logger,
		consume messagebus.ConsumeHook,
		serve connectrpc.ServeHook,
	) {
		fxLifecycle.Append(fx.StartStopHook(bestEffort.Start, bestEffort.Shutdown))
		relayLogger := logger.With(slog.String("component", "outbox"))
		run := lifecycle.Adapt("outbox", relay,
			// Run's ctx carries values only: Shutdown stops the Relay.
			lifecycle.WithRunContext(func() context.Context {
				return logging.NewContext(context.Background(), relayLogger)
			}),
			lifecycle.WithOnFatal(func(_ string, err error) {
				relayLogger.Error("shutting down: outbox relay stopped", logging.Error(err))
				if shutdownErr := shutdowner.Shutdown(fx.ExitCode(1)); shutdownErr != nil {
					relayLogger.Error("failed to request process shutdown", logging.Error(oops.Wrap(shutdownErr)))
				}
			}),
		)
		fxLifecycle.Append(fx.StartStopHook(run.Start, run.Shutdown))
		fxLifecycle.Append(consume.Hook)
		fxLifecycle.Append(serve.Hook)
	}),
)
