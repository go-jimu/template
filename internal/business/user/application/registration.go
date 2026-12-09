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
	// RequestID is the client's identity of this registration, the same on
	// every retry of it.
	RequestID string
	Name      string
	Password  string
	Email     string
}

// createUserFingerprint is what a retry must repeat to replay a registration.
// It leaves the password out: an unsalted digest of it would sit in
// idempotency_records, open to guessing, for the whole retention.
type createUserFingerprint struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// registrationSnapshot is the response the Guard stores for a registration
// and replays to its retries. It holds the User ID alone, so the table keeps
// no profile data, and its json tags are a stored contract: a snapshot
// written before a deploy is read after it, for the whole retention.
type registrationSnapshot struct {
	UserID string `json:"user_id"`
}

// CreateUser registers a User and records UserCreated with it, once per
// RequestID: a retry with the same RequestID, name, and email returns the
// registered User, as it is now, instead of registering again, also after an
// unknown commit outcome. A retry's password is not compared: the first one
// stays. Its error matches idempotency.ErrInProgress while the first is still
// running or its lease is held, and idempotency.ErrFingerprintMismatch when
// the RequestID came with another name or email.
//
// The User is built, and its password hashed, before the Guard is asked, so
// no lease or connection waits on the hash; a retry that replays discards
// that work. A dispatch error means the event cannot be recorded, so it rolls
// the registration back, and the request with it.
func (a *Application) CreateUser(ctx context.Context, cmd CreateUser) (*User, error) {
	user, err := domain.NewUser(cmd.Name, cmd.Password, cmd.Email)
	if err != nil {
		return nil, err
	}
	fingerprint, err := idempotency.Fingerprint(createUserFingerprint{Name: user.Name, Email: user.Email})
	if err != nil {
		return nil, oops.With("operation", "user.create.fingerprint").Wrap(err)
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
		return nil, oops.With("operation", "user.create.replay").With("user_id", snapshot.UserID).Wrap(err)
	}
	return AssembleUserEntity(registered), nil
}
