package infrastructure

import (
	"context"
	"time"

	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/go-jimu/template/internal/business/user/application/eventhandler"
	"github.com/samber/oops"
)

type registrationCounter struct {
	db *jimuxorm.DB
}

var _ eventhandler.RegistrationCounter = (*registrationCounter)(nil)

// NewRegistrationCounter returns the writer of the user_registration_daily read model.
func NewRegistrationCounter(db *jimuxorm.DB) eventhandler.RegistrationCounter {
	return &registrationCounter{db: db}
}

// Add counts one registration on day in ctx's transaction.
func (c *registrationCounter) Add(ctx context.Context, day time.Time) error {
	session, err := c.db.Session(ctx)
	if err != nil {
		return oops.With("operation", "user.registrations.add").Wrap(err)
	}
	if _, err = session.Exec(
		"INSERT INTO user_registration_daily (day, registrations) VALUES (?, 1) "+
			"ON DUPLICATE KEY UPDATE registrations = registrations + 1",
		day.Format(time.DateOnly),
	); err != nil {
		return oops.With("operation", "user.registrations.add").
			With("day", day.Format(time.DateOnly)).
			Wrap(err)
	}
	return nil
}
