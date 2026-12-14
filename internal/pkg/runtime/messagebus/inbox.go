package messagebus

import (
	"log/slog"
	"time"

	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/observe"
	"github.com/go-jimu/components/transaction"
	inboxmysql "github.com/go-jimu/contrib/message/inbox/mysql"
	jimumysql "github.com/go-jimu/contrib/transaction/mysql"
	"github.com/samber/oops"
)

// InboxConfig configures the Inbox; durations use Go syntax.
type InboxConfig struct {
	// Retention is how long a consumed message is remembered; it exceeds the
	// longest redelivery window, such as the topic's retention.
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
	if retention, err = time.ParseDuration(c.Retention); err != nil {
		return 0, 0, oops.With("option", "inbox.retention").With("value", c.Retention).Wrap(err)
	}
	if retention <= 0 {
		return 0, 0, oops.Errorf("inbox.retention %q must be positive", c.Retention)
	}
	if purgeInterval, err = time.ParseDuration(c.PurgeInterval); err != nil {
		return 0, 0, oops.With("option", "inbox.purge-interval").With("value", c.PurgeInterval).Wrap(err)
	}
	if purgeInterval <= 0 {
		return 0, 0, oops.Errorf("inbox.purge-interval %q must be positive", c.PurgeInterval)
	}
	return retention, purgeInterval, nil
}

// NewInbox creates the Inbox over inbox_records, whose Inbox.JoinTx records a
// message in a use case's own transaction.
func NewInbox(
	config InboxConfig,
	db *jimumysql.DB,
	transactor transaction.Transactor,
	logger *slog.Logger,
	observer observe.Observer,
) (*inbox.Inbox, error) {
	retention, purgeInterval, err := config.parse()
	if err != nil {
		return nil, err
	}
	store, err := inboxmysql.New(db)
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
