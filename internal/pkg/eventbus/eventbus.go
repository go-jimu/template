// Package eventbus builds the two Domain Event dispatchers. Use cases dispatch
// to the Outbox, inside their transaction; it records the events for the
// must-run handlers and hands every committed event to the best-effort
// dispatcher. pkg.Lifecycle starts both and shuts them down.
package eventbus

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/event/inmem"
	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/components/observe"
	"github.com/go-jimu/template/internal/pkg/telemetry"
	"github.com/samber/oops"
)

// Config configures the two Domain Event dispatchers: its own fields the
// best-effort dispatcher, and Outbox the Relay. Durations use Go syntax.
type Config struct {
	BufferSize     int          `json:"buffer-size" toml:"buffer-size" yaml:"buffer-size"`
	Workers        int          `json:"workers" toml:"workers" yaml:"workers"`
	HandlerTimeout string       `json:"handler-timeout" toml:"handler-timeout" yaml:"handler-timeout"`
	Outbox         OutboxConfig `json:"outbox" toml:"outbox" yaml:"outbox"`
}

// Validate checks Config, Outbox included.
func (c Config) Validate() error {
	if c.BufferSize < 1 {
		return fmt.Errorf("eventbus buffer-size must be positive")
	}
	if c.Workers < 1 {
		return fmt.Errorf("eventbus workers must be positive")
	}
	handlerTimeout, err := time.ParseDuration(c.HandlerTimeout)
	if err != nil {
		return oops.With("option", "handler-timeout").
			With("value", c.HandlerTimeout).
			Wrap(err)
	}
	if handlerTimeout <= 0 {
		return fmt.Errorf("eventbus handler-timeout must be positive")
	}
	return c.Outbox.Validate()
}

// NewBestEffort creates the in-memory dispatcher of best-effort handlers,
// such as cache invalidation, whose effect may be lost. The Outbox hands it
// every committed Domain Event; contexts bind handlers to the returned
// event.Subscriber with event.Bind. observer traces each handler run.
func NewBestEffort(
	config Config,
	logger *slog.Logger,
	observer observe.Observer,
) (*inmem.Dispatcher, event.Subscriber, error) {
	if err := config.Validate(); err != nil {
		return nil, nil, err
	}
	handlerTimeout, err := time.ParseDuration(config.HandlerTimeout)
	if err != nil {
		return nil, nil, oops.With("option", "handler-timeout").
			With("value", config.HandlerTimeout).
			Wrap(err)
	}

	eventLogger := logger.With(slog.String("component", "eventbus"))
	dispatcher := inmem.New(
		inmem.WithLogger(eventLogger),
		inmem.WithBufferSize(config.BufferSize),
		inmem.WithWorkers(config.Workers),
		inmem.WithHandlerTimeout(handlerTimeout),
		// A handler, and what it publishes, stays on the trace of the request
		// that raised the event, under a span of its own.
		inmem.WithPropagator(telemetry.ObservePropagator),
		inmem.WithObserver(observer),
		// Handlers log through this logger and name the event themselves.
		inmem.WithContextFactory(func(ctx context.Context, _ event.Event) context.Context {
			return logging.NewContext(ctx, eventLogger)
		}),
	)
	return dispatcher, dispatcher, nil
}
