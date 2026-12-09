// Package idempotency builds the Guard of the business database: the
// idempotency.Guard that write use cases taking a client request ID run
// through, its records kept in idempotency_records beside the business tables
// so a use case's writes and its replay snapshot commit together.
// pkg.Lifecycle runs its purge loop.
package idempotency

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/observe"
	"github.com/go-jimu/components/transaction"
	idempotencyxorm "github.com/go-jimu/contrib/idempotency/xorm"
	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/samber/oops"
)

// Config configures the Guard. Durations use Go syntax.
type Config struct {
	// Owner names this instance in record leases, at most 191 bytes. Empty
	// means the hostname, the pod name in Kubernetes.
	Owner string `json:"owner" toml:"owner" yaml:"owner"`
	// Lease bounds one execution: its ctx ends there, and a retry may then
	// reclaim the record and run the use case again.
	Lease string `json:"lease" toml:"lease" yaml:"lease"`
	// Retention is how long a completed record replays its response: a
	// retry after it runs the use case again.
	Retention string `json:"retention" toml:"retention" yaml:"retention"`
	// PurgeInterval is how often expired records are deleted.
	PurgeInterval string `json:"purge-interval" toml:"purge-interval" yaml:"purge-interval"`
}

// maxOwnerLength is the width of idempotency_records.owner; a longer owner
// fails every Acquire.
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
			return p, fmt.Errorf("idempotency.%s must be positive", d.name)
		}
		*d.into = parsed
	}
	if p.retention < p.lease {
		return p, errors.New("idempotency.retention cannot be below idempotency.lease")
	}
	if len(c.Owner) > maxOwnerLength {
		return p, fmt.Errorf("idempotency.owner is longer than %d bytes", maxOwnerLength)
	}
	return p, nil
}

// NewGuard creates the Guard over db: its Store is the contrib xorm store of
// idempotency_records, and transactor, db's own, runs the use cases of
// idempotency.DoWithin. observer traces each execution.
func NewGuard(
	config Config,
	db *jimuxorm.DB,
	transactor transaction.Transactor,
	logger *slog.Logger,
	observer observe.Observer,
) (*idempotency.Guard, error) {
	p, err := config.parse()
	if err != nil {
		return nil, err
	}
	store, err := idempotencyxorm.New(db)
	if err != nil {
		return nil, err
	}
	owner := config.Owner
	if owner == "" {
		owner, _ = os.Hostname()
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
