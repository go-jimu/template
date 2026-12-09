package messagebus

import (
	"log/slog"
	"time"

	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/observe"
	"github.com/go-jimu/components/transaction"
	inboxxorm "github.com/go-jimu/contrib/message/inbox/xorm"
	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/samber/oops"
)

// InboxConfig configures the Inbox. Durations use Go syntax.
type InboxConfig struct {
	// Retention is how long a consumed message is remembered: a redelivery
	// after it is applied again, so it exceeds the broker's longest
	// redelivery window, such as the topic's retention.
	Retention string `json:"retention" toml:"retention" yaml:"retention"`
	// PurgeInterval is how often expired records are deleted.
	PurgeInterval string `json:"purge-interval" toml:"purge-interval" yaml:"purge-interval"`
}

// Validate checks InboxConfig.
func (c InboxConfig) Validate() error {
	_, _, err := c.parse()
	return err
}

func (c InboxConfig) parse() (retention, purgeInterval time.Duration, err error) {
	if retention, err = time.ParseDuration(c.Retention); err != nil || retention <= 0 {
		return 0, 0, oops.With("option", "inbox.retention").With("value", c.Retention).
			Errorf("inbox.retention must be a positive duration")
	}
	if purgeInterval, err = time.ParseDuration(c.PurgeInterval); err != nil || purgeInterval <= 0 {
		return 0, 0, oops.With("option", "inbox.purge-interval").With("value", c.PurgeInterval).
			Errorf("inbox.purge-interval must be a positive duration")
	}
	return retention, purgeInterval, nil
}

// NewInbox creates the Inbox of the business database: its records live in
// inbox_records beside the business tables, and a use case records a message
// in its own transaction of transactor with Inbox.JoinTx. pkg.Lifecycle runs
// its purge loop. observer traces each deduplication.
func NewInbox(
	config InboxConfig,
	db *jimuxorm.DB,
	transactor transaction.Transactor,
	logger *slog.Logger,
	observer observe.Observer,
) (*inbox.Inbox, error) {
	retention, purgeInterval, err := config.parse()
	if err != nil {
		return nil, err
	}
	store, err := inboxxorm.New(db)
	if err != nil {
		return nil, err
	}
	return inbox.New(store, transactor,
		inbox.WithRetention(retention),
		inbox.WithPurgeInterval(purgeInterval),
		inbox.WithLogger(logger.With(slog.String("component", "inbox"))),
		inbox.WithObserver(observer),
	)
}
