// Package eventbus builds the best-effort Domain Event dispatcher and picks the
// event.Dispatcher use cases dispatch to: the Outbox when the outbox
// capability is composed, which records events for must-run Event Handlers in
// the use case's transaction and hands every committed event on, otherwise the
// best-effort dispatcher itself. Every Event Handler run stays on the trace of
// the request that raised the event, under a span of its own, and logs through
// the ctx's logger.
package eventbus

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/event/inmem"
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/components/observe"
	"github.com/go-jimu/template/internal/pkg/runtime/telemetry"
	"github.com/samber/oops"
	"go.uber.org/fx"
)

// Config configures the best-effort dispatcher; durations use Go syntax.
type Config struct {
	BufferSize     int    `json:"buffer-size" toml:"buffer-size" yaml:"buffer-size"`
	Workers        int    `json:"workers" toml:"workers" yaml:"workers"`
	HandlerTimeout string `json:"handler-timeout" toml:"handler-timeout" yaml:"handler-timeout"`
}

// Validate checks Config.
func (c Config) Validate() error {
	if c.BufferSize < 1 {
		return oops.Errorf("eventbus buffer-size must be positive")
	}
	if c.Workers < 1 {
		return oops.Errorf("eventbus workers must be positive")
	}
	handlerTimeout, err := time.ParseDuration(c.HandlerTimeout)
	if err != nil {
		return oops.With("option", "handler-timeout").
			With("value", c.HandlerTimeout).
			Wrap(err)
	}
	if handlerTimeout <= 0 {
		return oops.Errorf("eventbus handler-timeout must be positive")
	}
	return nil
}

// NewBestEffort creates the in-memory dispatcher for Event Handlers whose
// effect may be lost, bound with event.Bind.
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
		inmem.WithPropagator(telemetry.ObservePropagator),
		inmem.WithObserver(observer),
		inmem.WithContextFactory(func(ctx context.Context, _ event.Event) context.Context {
			return logging.NewContext(ctx, eventLogger)
		}),
	)
	return dispatcher, dispatcher, nil
}

// DispatcherIn takes the Outbox when the outbox capability provides one.
type DispatcherIn struct {
	fx.In
	BestEffort *inmem.Dispatcher
	Outbox     *outbox.Outbox `optional:"true"`
}

// NewDispatcher returns the Outbox when one is composed, otherwise the best-effort dispatcher.
func NewDispatcher(in DispatcherIn) event.Dispatcher {
	if in.Outbox != nil {
		return in.Outbox
	}
	return in.BestEffort
}
