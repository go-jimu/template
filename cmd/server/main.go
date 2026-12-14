// Command server runs the service: it loads configs/server (or CONFIG_DIR),
// tags logs with the trace of their ctx, and runs the bounded-context modules
// on Fx.
package main

import (
	"cmp"
	"log/slog"
	"os"
	"time"

	"github.com/go-jimu/components/config/loader"
	"github.com/go-jimu/components/logging"
	otelobs "github.com/go-jimu/contrib/observe/otel"
	"github.com/go-jimu/template/internal/business/notification"
	"github.com/go-jimu/template/internal/business/user"
	"github.com/go-jimu/template/internal/pkg/runtime"
	"github.com/go-jimu/template/internal/pkg/runtime/connectrpc"
	"github.com/go-jimu/template/internal/pkg/runtime/database"
	"github.com/go-jimu/template/internal/pkg/runtime/eventbus"
	"github.com/go-jimu/template/internal/pkg/runtime/idempotency"
	"github.com/go-jimu/template/internal/pkg/runtime/messagebus"
	"github.com/go-jimu/template/internal/pkg/runtime/outbox"
	"github.com/go-jimu/template/internal/pkg/runtime/task"
	"github.com/samber/oops"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
)

// Option holds each component's configuration section.
type Option struct {
	fx.Out
	Logger      logging.Options        `json:"logger" toml:"logger" yaml:"logger"`
	PostgreSQL  database.Option        `json:"postgresql" toml:"postgresql" yaml:"postgresql"`
	EventBus    eventbus.Config        `json:"eventbus" toml:"eventbus" yaml:"eventbus"`
	Outbox      outbox.Config          `json:"outbox" toml:"outbox" yaml:"outbox"`
	Idempotency idempotency.Config     `json:"idempotency" toml:"idempotency" yaml:"idempotency"`
	Kafka       messagebus.Option      `json:"kafka" toml:"kafka" yaml:"kafka"`
	Inbox       messagebus.InboxConfig `json:"inbox" toml:"inbox" yaml:"inbox"`
	Task        task.Config            `json:"task" toml:"task" yaml:"task"`
	Connect     connectrpc.Option      `json:"connect" toml:"connect" yaml:"connect"`
}

const defaultConfigDirectory = "./configs/server"

// application lists the shared runtime, each capability, and each bounded
// context, with runtime.Lifecycle last so every RPC, Event, Message, and Task
// Handler is bound before the runtimes start.
func application(option Option) fx.Option {
	return fx.Options(
		fx.Supply(option),
		fx.Provide(logging.New),
		fx.WithLogger(fxLogger),
		runtime.Module,
		outbox.Module,
		idempotency.Module,
		messagebus.Module,
		task.Module,
		user.Module,
		notification.Module,
		runtime.Lifecycle,
		fx.StartTimeout(15*time.Second),
		fx.StopTimeout(30*time.Second),
	)
}

// fxLogger logs Fx's events at Debug and its errors at Error.
func fxLogger(logger *slog.Logger) fxevent.Logger {
	fxLogger := &fxevent.SlogLogger{Logger: logger.With(slog.String("component", "fx"))}
	fxLogger.UseLogLevel(slog.LevelDebug)
	return fxLogger
}

func main() {
	logging.Apply(logging.WithHandleFunc(otelobs.LogAttrs))
	configDirectory := cmp.Or(os.Getenv("CONFIG_DIR"), defaultConfigDirectory)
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
