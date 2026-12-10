package infrastructure

import (
	"context"
	"time"

	jimupgx "github.com/go-jimu/contrib/transaction/pgx"
	"github.com/go-jimu/template/internal/business/user/application/eventhandler"
	"github.com/samber/oops"
)

type registrationCountRepository struct {
	db *jimupgx.DB
}

var _ eventhandler.RegistrationCountRepository = (*registrationCountRepository)(nil)

// NewRegistrationCountRepository returns the writer of the user_registration_daily read model.
func NewRegistrationCountRepository(db *jimupgx.DB) eventhandler.RegistrationCountRepository {
	return &registrationCountRepository{db: db}
}

// Add counts one registration on day in ctx's transaction.
func (r *registrationCountRepository) Add(ctx context.Context, day time.Time) error {
	errs := oops.With("day", day.Format(time.DateOnly))
	session, err := r.db.Session(ctx)
	if err != nil {
		return errs.Wrap(err)
	}
	if _, err = session.Exec(ctx,
		`INSERT INTO user_registration_daily (day, registrations) VALUES ($1, 1)
		 ON CONFLICT (day) DO UPDATE SET registrations = user_registration_daily.registrations + 1`,
		day,
	); err != nil {
		return errs.Wrap(err)
	}
	return nil
}
