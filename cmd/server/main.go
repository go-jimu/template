// Command server runs the service: it loads configs/server, selects the
// bounded-context modules, sets process timeouts, and runs Fx. Run it from
// the repository root.
package main

import (
	"log/slog"
	"os"
	"time"

	"github.com/go-jimu/components/config/loader"
	"github.com/go-jimu/components/logging"
	otelobs "github.com/go-jimu/contrib/observe/otel"
	"github.com/go-jimu/template/internal/business/notification"
	"github.com/go-jimu/template/internal/business/user"
	"github.com/go-jimu/template/internal/pkg"
	"github.com/go-jimu/template/internal/pkg/connectrpc"
	"github.com/go-jimu/template/internal/pkg/database"
	"github.com/go-jimu/template/internal/pkg/eventbus"
	"github.com/go-jimu/template/internal/pkg/idempotency"
	"github.com/go-jimu/template/internal/pkg/messagebus"
	"github.com/go-jimu/template/internal/pkg/task"
	"github.com/samber/oops"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
)

// Option aggregates component-owned runtime options for Fx injection.
type Option struct {
	fx.Out
	Logger      logging.Options        `json:"logger" toml:"logger" yaml:"logger"`
	MySQL       database.Option        `json:"mysql" toml:"mysql" yaml:"mysql"`
	EventBus    eventbus.Config        `json:"eventbus" toml:"eventbus" yaml:"eventbus"`
	Idempotency idempotency.Config     `json:"idempotency" toml:"idempotency" yaml:"idempotency"`
	Kafka       messagebus.Option      `json:"kafka" toml:"kafka" yaml:"kafka"`
	Inbox       messagebus.InboxConfig `json:"inbox" toml:"inbox" yaml:"inbox"`
	Task        task.Config            `json:"task" toml:"task" yaml:"task"`
	Connect     connectrpc.Option      `json:"connect" toml:"connect" yaml:"connect"`
}

// configDirectory is relative to the repository root, where the server runs.
const configDirectory = "./configs/server"

// application lists the modules in start order. pkg.Lifecycle comes last, so
// the bounded contexts have bound their handlers before it starts the
// runtimes.
func application(option Option) fx.Option {
	return fx.Options(
		fx.Supply(option),
		fx.Provide(logging.New),
		fx.WithLogger(fxLogger),
		pkg.Module,
		user.Module,
		notification.Module,
		pkg.Lifecycle,
		fx.StartTimeout(15*time.Second),
		fx.StopTimeout(30*time.Second),
	)
}

// fxLogger logs Fx's events through the process logger: the dependency graph,
// such as each provide, invoke, and hook, at Debug, and errors, such as a
// failed constructor or start hook, at Error.
func fxLogger(logger *slog.Logger) fxevent.Logger {
	fxLogger := &fxevent.SlogLogger{Logger: logger.With(slog.String("component", "fx"))}
	fxLogger.UseLogLevel(slog.LevelDebug)
	return fxLogger
}

func main() {
	// Every log written with the ctx of traced work names its trace and span.
	logging.Apply(logging.WithHandleFunc(otelobs.LogAttrs))
	var option Option
	if err := loader.Load(
		&option,
		loader.WithConfigurationDirectory(configDirectory, "defaults"),
	); err != nil {
		slog.Error("failed to load configuration", logging.Error(oops.Wrap(err)))
		os.Exit(1)
	}
	app := fx.New(application(option))
	slog.Info("starting application")
	app.Run()
}
