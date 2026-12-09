package eventbus

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/event/inmem"
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/observe"
	"github.com/go-jimu/components/retry"
	outboxxorm "github.com/go-jimu/contrib/event/outbox/xorm"
	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/go-jimu/template/internal/pkg/telemetry"
	"github.com/samber/oops"
)

// OutboxConfig configures the Relay; durations use Go syntax.
type OutboxConfig struct {
	// Owner names this instance in record leases, at most 191 bytes; empty
	// means the hostname.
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
func (c OutboxConfig) Validate() error {
	_, err := c.parse()
	return err
}

func (c OutboxConfig) parse() (outboxPolicy, error) {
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
			return p, fmt.Errorf("eventbus outbox.%s must be positive", d.name)
		}
		*d.into = parsed
	}
	if len(c.Owner) > maxOwnerLength {
		return p, fmt.Errorf("eventbus outbox.owner is longer than %d bytes", maxOwnerLength)
	}
	if c.Workers < 1 || c.BatchSize < 1 {
		return p, errors.New("eventbus outbox.workers and outbox.batch-size must be positive")
	}
	if p.maxBackoff < p.minBackoff {
		return p, errors.New("eventbus outbox.max-backoff cannot be below outbox.min-backoff")
	}
	return p, nil
}

// NewOutbox creates the Outbox on the business database, which contexts bind
// must-run handlers to with outbox.Bind.
func NewOutbox(
	config Config,
	db *jimuxorm.DB,
	registry *outbox.Registry,
	bestEffort *inmem.Dispatcher,
	logger *slog.Logger,
	observer observe.Observer,
) (*outbox.Outbox, event.Dispatcher, error) {
	policy, err := config.Outbox.parse()
	if err != nil {
		return nil, nil, err
	}
	store, err := outboxxorm.New(db)
	if err != nil {
		return nil, nil, err
	}
	owner := config.Outbox.Owner
	if owner == "" {
		owner, _ = os.Hostname()
	}
	o, err := outbox.New(store, registry,
		outbox.WithLogger(logger.With(slog.String("component", "outbox"))),
		outbox.WithOwner(owner),
		outbox.WithLease(policy.lease),
		outbox.WithPollInterval(policy.pollInterval),
		outbox.WithWorkers(config.Outbox.Workers),
		outbox.WithBatchSize(config.Outbox.BatchSize),
		outbox.WithBackoff(retry.Exponential(retry.ExponentialConfig{
			Min: policy.minBackoff,
			Max: policy.maxBackoff,
		})),
		outbox.WithRetention(policy.retention),
		outbox.WithBestEffort(bestEffort),
		outbox.WithPropagator(telemetry.ObservePropagator),
		outbox.WithObserver(observer),
	)
	if err != nil {
		return nil, nil, err
	}
	return o, o, nil
}
