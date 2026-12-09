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

// CreateUser registers a User and records UserCreated with it, once per
// RequestID: a retry with the same RequestID, name, and email returns the
// first registration's result instead of registering again, also after an
// unknown commit outcome. Its error matches idempotency.ErrInProgress while
// the first is still running, and idempotency.ErrFingerprintMismatch when the
// RequestID came with another name or email.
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
	result, _, err := idempotency.DoWithin(ctx, a.guard, request, func(ctx context.Context) (User, error) {
		if err := a.repository.Save(ctx, user); err != nil {
			return User{}, err
		}
		if err := a.dispatcher.DispatchAll(ctx, user.Events.Drain()); err != nil {
			return User{}, err
		}
		return *AssembleUserEntity(user), nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}
