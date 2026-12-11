package runtime

import (
	"cmp"
	"context"
	"log/slog"
	"slices"

	"github.com/go-jimu/components/lifecycle"
	"github.com/go-jimu/components/logging"
	"github.com/samber/oops"
	"go.uber.org/fx"
)

// Stage orders the runtimes: Lifecycle starts them by ascending Stage, then
// by Name, and shuts them down in reverse.
type Stage int

const (
	// StageDispatch is the best-effort dispatcher, which every later stage may
	// raise Domain Events to.
	StageDispatch Stage = iota
	// StageRelay is the Outbox Relay, which hands committed events to the
	// best-effort dispatcher.
	StageRelay
	// StageMaintain is the background loops, such as the purge loops of the
	// idempotency Guard and the Inbox.
	StageMaintain
	// StageConsume is the entry points that pull work: message consumers and
	// task workers.
	StageConsume
	// StageServe is the RPC server, last, so readiness reports SERVING only
	// once everything else runs.
	StageServe
)

// Runtime is one component that Lifecycle runs. Its Name is a constant,
// unique among the process's runtimes, because Lifecycle orders them, tags
// their logs and reports their start and shutdown errors by name.
type Runtime struct {
	Name    string
	Stage   Stage
	Service lifecycle.Service
}

// Contribute provides the Runtime that constructor returns to Lifecycle.
func Contribute(constructor any) fx.Option {
	return fx.Provide(fx.Annotate(constructor, fx.ResultTags(`group:"runtimes"`)))
}

// Background adapts runner into a Runtime whose Run ctx carries logger, tagged
// with the runtime's name.
func Background(name string, stage Stage, runner lifecycle.Runner, logger *slog.Logger) Runtime {
	runLogger := logger.With(slog.String("component", name))
	return Runtime{
		Name:  name,
		Stage: stage,
		Service: lifecycle.Adapt(name, runner, lifecycle.WithRunContext(func() context.Context {
			return logging.NewContext(context.Background(), runLogger)
		})),
	}
}

type lifecycleIn struct {
	fx.In
	Lifecycle  fx.Lifecycle
	Shutdowner fx.Shutdowner
	Logger     *slog.Logger
	Runtimes   []Runtime `group:"runtimes"`
}

// Lifecycle runs every contributed Runtime in one lifecycle.Group that one Fx
// hook starts and shuts down; list it after every module, so RPC, Event,
// Message, and Task Handlers are bound before the runtimes start.
//
// Shutdown lets each runtime finish its running work; unfinished records and
// messages wait for the next instance or redelivery, and only the best-effort
// dispatcher can lose work. A runtime that stops serving on its own shuts the
// process down.
//
// Shared resources, such as the database pool, the Kafka and task clients, and
// the TracerProvider, stay in their constructors' Fx hooks, which start
// before the Group and stop after it, within the same fx.StopTimeout. Their
// timeouts add up, so the deployment's kill grace period exceeds
// fx.StopTimeout.
var Lifecycle = fx.Module(
	"internal.lifecycle",
	fx.Invoke(func(in lifecycleIn) error {
		group := lifecycle.NewGroup(lifecycle.WithGroupOnFatal(func(name string, err error) {
			in.Logger.Error("shutting down: runtime stopped serving",
				slog.String("component", name), logging.Error(err))
			if shutdownErr := in.Shutdowner.Shutdown(fx.ExitCode(1)); shutdownErr != nil {
				in.Logger.Error("failed to request process shutdown", logging.Error(oops.Wrap(shutdownErr)))
			}
		}))
		runtimes := slices.SortedFunc(slices.Values(in.Runtimes), func(a, b Runtime) int {
			return cmp.Or(cmp.Compare(a.Stage, b.Stage), cmp.Compare(a.Name, b.Name))
		})
		for _, runtime := range runtimes {
			if err := group.Add(runtime.Name, runtime.Service); err != nil {
				return oops.With("runtime", runtime.Name).Wrap(err)
			}
		}
		in.Lifecycle.Append(fx.StartStopHook(group.Start, group.Shutdown))
		return nil
	}),
)
