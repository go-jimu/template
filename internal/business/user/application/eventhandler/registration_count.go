// Package eventhandler reacts to the User context's own Domain Events with
// business decisions; publishing Integration Messages is a translation in
// infrastructure/publication.
package eventhandler

import (
	"context"
	"time"

	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/samber/oops"
)

// RegistrationCountHandlerName keys RegistrationCountHandler's outbox records;
// renaming it orphans the records still pending under the old name.
const RegistrationCountHandlerName = "user.count-daily-registrations"

// RegistrationCountRepository writes the daily registrations read model in
// the caller's transaction.
type RegistrationCountRepository interface {
	// Add counts one registration on day, a UTC midnight, in ctx's transaction.
	Add(ctx context.Context, day time.Time) error
}

// RegistrationCountHandler is the must-run Event Handler that counts Users
// registered per UTC day. It adds the count and marks its outbox record done
// in one transaction, so a rerun of a counted event changes nothing.
type RegistrationCountHandler struct {
	transactor transaction.Transactor
	counts     RegistrationCountRepository
}

// NewRegistrationCountHandler creates the daily registrations projector.
func NewRegistrationCountHandler(
	transactor transaction.Transactor,
	counts RegistrationCountRepository,
) *RegistrationCountHandler {
	return &RegistrationCountHandler{transactor: transactor, counts: counts}
}

// Handle counts the registration on its UTC day, failing an event without a creation time with outbox.ErrPermanent.
func (h *RegistrationCountHandler) Handle(ctx context.Context, created domain.UserCreated) error {
	if created.OccurredAt.IsZero() {
		return oops.With("user_id", created.UserID).Wrapf(outbox.ErrPermanent, "UserCreated has no occurred_at to count it on")
	}
	day := RegistrationDay(created.OccurredAt)
	return h.transactor.Within(ctx, func(ctx context.Context) error {
		if err := h.counts.Add(ctx, day); err != nil {
			return err
		}
		return outbox.MarkDone(ctx)
	})
}

// RegistrationDay returns t's UTC calendar day at midnight.
func RegistrationDay(t time.Time) time.Time {
	year, month, day := t.UTC().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
