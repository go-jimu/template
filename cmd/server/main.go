// Command server runs the service from the repository root: it loads
// configs/server, tags logs with the trace of their ctx, and runs the
// bounded-context modules on Fx.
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
	"github.com/go-jimu/template/internal/pkg/outbox"
	"github.com/go-jimu/template/internal/pkg/task"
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

const configDirectory = "./configs/server"

// application lists the shared runtime, each capability, and each bounded
// context, with pkg.Lifecycle last so every RPC, Event, Message, and Task
// Handler is bound before the runtimes start.
func application(option Option) fx.Option {
	return fx.Options(
		fx.Supply(option),
		fx.Provide(logging.New),
		fx.WithLogger(fxLogger),
		pkg.Module,
		outbox.Module,
		idempotency.Module,
		messagebus.Module,
		task.Module,
		user.Module,
		notification.Module,
		pkg.Lifecycle,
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
