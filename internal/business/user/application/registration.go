package application

import (
	"context"

	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/samber/oops"
)

// createUserScope names registration among the requests the Guard records.
const createUserScope = "user.create"

// CreateUser is the command of Application.CreateUser.
type CreateUser struct {
	// RequestID identifies the registration across its retries.
	RequestID string
	Name      string
	Password  string
	Email     string
}

// createUserFingerprint is what a retry must repeat; it leaves the password
// out, since an unsalted digest of it would sit in idempotency_records open
// to guessing.
type createUserFingerprint struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// registrationSnapshot is the replay the Guard stores for a registration: the
// User ID alone, so the table keeps no profile data. Its json tags are a
// stored contract read across deploys.
type registrationSnapshot struct {
	UserID string `json:"user_id"`
}

// CreateUser registers a User once per RequestID, returning the registered User to a retry with the same name and email, idempotency.ErrFingerprintMismatch to one with others, and idempotency.ErrInProgress while the first still runs.
//
// NewUser runs before the Guard's gate: it reads only its input, and keeping
// its bcrypt hash outside DoWithin keeps it off the transaction's connection.
// The cost is that a retry hashes again, and that a retry of a registration
// made before a rule tightened fails that rule instead of replaying.
func (a *Application) CreateUser(ctx context.Context, cmd CreateUser) (*User, error) {
	user, err := domain.NewUser(cmd.Name, cmd.Password, cmd.Email)
	if err != nil {
		return nil, err
	}
	fingerprint, err := idempotency.Fingerprint(createUserFingerprint{Name: user.Name, Email: user.Email})
	if err != nil {
		return nil, oops.Wrap(err)
	}
	request := idempotency.Request{Scope: createUserScope, Key: cmd.RequestID, Fingerprint: fingerprint}
	snapshot, replayed, err := idempotency.DoWithin(ctx, a.guard, request,
		func(ctx context.Context) (registrationSnapshot, error) {
			if err := a.repository.Save(ctx, user); err != nil {
				return registrationSnapshot{}, err
			}
			if err := a.dispatcher.DispatchAll(ctx, user.Events.Drain()); err != nil {
				return registrationSnapshot{}, err
			}
			return registrationSnapshot{UserID: user.ID}, nil
		})
	if err != nil {
		return nil, err
	}
	if !replayed {
		return AssembleUserEntity(user), nil
	}
	registered, err := a.repository.Get(ctx, snapshot.UserID)
	if err != nil {
		return nil, err
	}
	return AssembleUserEntity(registered), nil
}
