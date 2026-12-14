// Package outbox is the outbox capability: the Outbox on the business
// database, which records a use case's events for must-run Event Handlers in
// its transaction, and the Relay that runs them after commit until they
// succeed. Contexts bind must-run Event Handlers with outbox.Bind of
// components/event/outbox; eventbus.NewDispatcher makes the Outbox the
// event.Dispatcher of use cases.
package outbox

import (
	"log/slog"
	"time"

	"github.com/go-jimu/components/event/inmem"
	eventoutbox "github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/observe"
	"github.com/go-jimu/components/retry"
	outboxmysql "github.com/go-jimu/contrib/event/outbox/mysql"
	jimumysql "github.com/go-jimu/contrib/transaction/mysql"
	"github.com/go-jimu/template/internal/pkg/runtime"
	"github.com/go-jimu/template/internal/pkg/runtime/telemetry"
	"github.com/samber/oops"
	"go.uber.org/fx"
)

// Config configures the Relay; durations use Go syntax.
type Config struct {
	// Owner names this instance in record leases, at most 191 bytes; empty
	// means the hostname, or a random name without one.
	Owner        string `json:"owner" toml:"owner" yaml:"owner"`
	Lease        string `json:"lease" toml:"lease" yaml:"lease"`
	PollInterval string `json:"poll-interval" toml:"poll-interval" yaml:"poll-interval"`
	Workers      int    `json:"workers" toml:"workers" yaml:"workers"`
	BatchSize    int    `json:"batch-size" toml:"batch-size" yaml:"batch-size"`
	MinBackoff   string `json:"min-backoff" toml:"min-backoff" yaml:"min-backoff"`
	MaxBackoff   string `json:"max-backoff" toml:"max-backoff" yaml:"max-backoff"`
	Retention    string `json:"retention" toml:"retention" yaml:"retention"`
}

// maxOwnerLength is the width of outbox_records.lease_owner.
const maxOwnerLength = 191

type outboxPolicy struct {
	lease, pollInterval, minBackoff, maxBackoff, retention time.Duration
}

// Validate checks the Outbox policy.
func (c Config) Validate() error {
	_, err := c.parse()
	return err
}

func (c Config) parse() (outboxPolicy, error) {
	var p outboxPolicy
	for _, d := range []struct {
		name  string
		value string
		into  *time.Duration
	}{
		{"lease", c.Lease, &p.lease},
		{"poll-interval", c.PollInterval, &p.pollInterval},
		{"min-backoff", c.MinBackoff, &p.minBackoff},
		{"max-backoff", c.MaxBackoff, &p.maxBackoff},
		{"retention", c.Retention, &p.retention},
	} {
		parsed, err := time.ParseDuration(d.value)
		if err != nil {
			return p, oops.With("option", "outbox."+d.name).With("value", d.value).Wrap(err)
		}
		if parsed <= 0 {
			return p, oops.Errorf("outbox.%s must be positive", d.name)
		}
		*d.into = parsed
	}
	if len(c.Owner) > maxOwnerLength {
		return p, oops.Errorf("outbox.owner is longer than %d bytes", maxOwnerLength)
	}
	if c.Workers < 1 || c.BatchSize < 1 {
		return p, oops.New("outbox.workers and outbox.batch-size must be positive")
	}
	if p.maxBackoff < p.minBackoff {
		return p, oops.New("outbox.max-backoff cannot be below outbox.min-backoff")
	}
	return p, nil
}

// NewOutbox creates the Outbox on the business database, handing committed events to bestEffort.
func NewOutbox(
	config Config,
	db *jimumysql.DB,
	registry *eventoutbox.Registry,
	bestEffort *inmem.Dispatcher,
	logger *slog.Logger,
	observer observe.Observer,
) (*eventoutbox.Outbox, error) {
	policy, err := config.parse()
	if err != nil {
		return nil, err
	}
	store, err := outboxmysql.New(db)
	if err != nil {
		return nil, err
	}
	owner := config.Owner
	if owner == "" {
		owner = runtime.Hostname(logger)
	}
	o, err := eventoutbox.New(store, registry,
		eventoutbox.WithLogger(logger.With(slog.String("component", "outbox"))),
		eventoutbox.WithOwner(owner),
		eventoutbox.WithLease(policy.lease),
		eventoutbox.WithPollInterval(policy.pollInterval),
		eventoutbox.WithWorkers(config.Workers),
		eventoutbox.WithBatchSize(config.BatchSize),
		eventoutbox.WithBackoff(retry.Exponential(retry.ExponentialConfig{
			Min: policy.minBackoff,
			Max: policy.maxBackoff,
		})),
		eventoutbox.WithRetention(policy.retention),
		eventoutbox.WithBestEffort(bestEffort),
		eventoutbox.WithPropagator(telemetry.ObservePropagator),
		eventoutbox.WithObserver(observer),
	)
	if err != nil {
		return nil, err
	}
	return o, nil
}

// Module provides the Outbox and its Registry, and runs the Relay.
var Module = fx.Module(
	"internal.outbox",
	fx.Provide(eventoutbox.NewRegistry),
	fx.Provide(NewOutbox),
	runtime.Contribute(func(relay *eventoutbox.Outbox, logger *slog.Logger) runtime.Runtime {
		return runtime.Background("outbox", runtime.StageRelay, relay, logger)
	}),
)
