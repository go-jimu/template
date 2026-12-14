// Package idempotency builds the idempotency.Guard that write use cases
// taking a client request ID run through. Its records live in
// idempotency_records beside the business tables, so a use case's writes and
// its replay snapshot commit together. Module provides it and runs its purge
// loop.
package idempotency

import (
	"log/slog"
	"time"

	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/observe"
	"github.com/go-jimu/components/transaction"
	idempotencymysql "github.com/go-jimu/contrib/idempotency/mysql"
	jimumysql "github.com/go-jimu/contrib/transaction/mysql"
	"github.com/go-jimu/template/internal/pkg/runtime"
	"github.com/samber/oops"
	"go.uber.org/fx"
)

// Config configures the Guard; durations use Go syntax.
type Config struct {
	// Owner names this instance in record leases, at most 191 bytes; empty
	// means the hostname, or a random name without one.
	Owner string `json:"owner" toml:"owner" yaml:"owner"`
	// Lease bounds one execution; a retry after it may run the use case again.
	Lease string `json:"lease" toml:"lease" yaml:"lease"`
	// Retention is how long a completed record replays its response.
	Retention string `json:"retention" toml:"retention" yaml:"retention"`
	// PurgeInterval is how often expired records are deleted.
	PurgeInterval string `json:"purge-interval" toml:"purge-interval" yaml:"purge-interval"`
}

// maxOwnerLength is the width of idempotency_records.owner.
const maxOwnerLength = 191

type policy struct {
	lease, retention, purgeInterval time.Duration
}

// Validate checks Config.
func (c Config) Validate() error {
	_, err := c.parse()
	return err
}

func (c Config) parse() (policy, error) {
	var p policy
	for _, d := range []struct {
		name  string
		value string
		into  *time.Duration
	}{
		{"lease", c.Lease, &p.lease},
		{"retention", c.Retention, &p.retention},
		{"purge-interval", c.PurgeInterval, &p.purgeInterval},
	} {
		parsed, err := time.ParseDuration(d.value)
		if err != nil {
			return p, oops.With("option", "idempotency."+d.name).With("value", d.value).Wrap(err)
		}
		if parsed <= 0 {
			return p, oops.Errorf("idempotency.%s must be positive", d.name)
		}
		*d.into = parsed
	}
	if p.retention < p.lease {
		return p, oops.New("idempotency.retention cannot be below idempotency.lease")
	}
	if len(c.Owner) > maxOwnerLength {
		return p, oops.Errorf("idempotency.owner is longer than %d bytes", maxOwnerLength)
	}
	return p, nil
}

// NewGuard creates the Guard over idempotency_records, running
// idempotency.DoWithin use cases in transactor and tracing each with observer.
func NewGuard(
	config Config,
	db *jimumysql.DB,
	transactor transaction.Transactor,
	logger *slog.Logger,
	observer observe.Observer,
) (*idempotency.Guard, error) {
	p, err := config.parse()
	if err != nil {
		return nil, err
	}
	store, err := idempotencymysql.New(db)
	if err != nil {
		return nil, err
	}
	owner := config.Owner
	if owner == "" {
		owner = runtime.Hostname(logger)
	}
	return idempotency.New(store,
		idempotency.WithTransactor(transactor),
		idempotency.WithOwner(owner),
		idempotency.WithLease(p.lease),
		idempotency.WithTTL(p.retention),
		idempotency.WithPurgeInterval(p.purgeInterval),
		idempotency.WithLogger(logger.With(slog.String("component", "idempotency"))),
		idempotency.WithObserver(observer),
	)
}

// Module provides the Guard and runs its purge loop.
var Module = fx.Module(
	"internal.idempotency",
	fx.Provide(NewGuard),
	runtime.Contribute(func(guard *idempotency.Guard, logger *slog.Logger) runtime.Runtime {
		return runtime.Background("idempotency", runtime.StageMaintain, guard, logger)
	}),
)
