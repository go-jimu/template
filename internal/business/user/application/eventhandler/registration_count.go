// Package eventhandler reacts to the User context's own Domain Events with a
// business decision. Publishing an Integration Message is not one: that is a
// translation in infrastructure/publication.
package eventhandler

import (
	"context"
	"time"

	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/samber/oops"
)

// RegistrationCounter is the write port of the daily registrations read
// model.
type RegistrationCounter interface {
	// Add counts one registration on day, a UTC date at midnight, in the
	// transaction of ctx.
	Add(ctx context.Context, day time.Time) error
}

// RegistrationCountHandler projects UserCreated into the number of Users
// registered per UTC day. It is a must-run handler: the Outbox records
// UserCreated with the User, so no registration goes uncounted.
//
// A count is not idempotent, and the Relay runs a record at least once, so
// Handle adds the count and calls outbox.MarkDone in one transaction of the
// Outbox's database: the count and the record's progress commit together, and
// a rerun of a counted event changes nothing.
type RegistrationCountHandler struct {
	transactor transaction.Transactor
	counter    RegistrationCounter
}

// NewRegistrationCountHandler creates the daily registrations projector.
func NewRegistrationCountHandler(
	transactor transaction.Transactor,
	counter RegistrationCounter,
) *RegistrationCountHandler {
	return &RegistrationCountHandler{transactor: transactor, counter: counter}
}

// Name keys this handler's outbox records; it stays the same across
// versions.
func (*RegistrationCountHandler) Name() string { return "user.count-daily-registrations" }

// Handle counts the registration on the UTC day the User was created. An
// event without its creation time cannot be placed on a day, which every
// rerun repeats, so it fails its record with outbox.ErrPermanent.
func (h *RegistrationCountHandler) Handle(ctx context.Context, created domain.UserCreated) error {
	if created.OccurredAt.IsZero() {
		return oops.With("user_id", created.UserID).
			Wrapf(outbox.ErrPermanent, "UserCreated has no occurred_at to count it on")
	}
	day := RegistrationDay(created.OccurredAt)
	return h.transactor.Within(ctx, func(ctx context.Context) error {
		if err := h.counter.Add(ctx, day); err != nil {
			return err
		}
		return outbox.MarkDone(ctx)
	})
}

// RegistrationDay returns the UTC calendar day of t, at midnight: a User
// counts on the same day whatever the time zone of the instance that handles
// the event.
func RegistrationDay(t time.Time) time.Time {
	year, month, day := t.UTC().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
