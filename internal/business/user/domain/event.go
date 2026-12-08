package domain

import (
	"time"

	"github.com/go-jimu/components/event"
)

const (
	// EventKindUserCreated identifies the UserCreated Domain Event inside the User context.
	EventKindUserCreated event.Kind = "user.created"
	// EventKindPasswordChanged identifies the PasswordChanged Domain Event.
	EventKindPasswordChanged event.Kind = "user.password-changed"
)

// UserCreated records the fact that a new User Aggregate was created.
//
// Its JSON form is stored in outbox records until the Relay runs them, so the
// tags are a contract: add fields, and keep existing names decodable.
type UserCreated struct {
	UserID     string    `json:"user_id"`
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	OccurredAt time.Time `json:"occurred_at"`
}

// Kind implements event.Event.
func (UserCreated) Kind() event.Kind { return EventKindUserCreated }

// Key implements event.Keyed, so the events of one User are handled in order.
func (e UserCreated) Key() string { return e.UserID }

// PasswordChanged records that a User replaced their password. It carries no
// credential, only the fact.
//
// Its JSON form is stored in outbox records until the Relay runs them, so the
// tags are a contract: add fields, and keep existing names decodable.
type PasswordChanged struct {
	UserID     string    `json:"user_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

// Kind implements event.Event.
func (PasswordChanged) Kind() event.Kind { return EventKindPasswordChanged }

// Key implements event.Keyed, so the events of one User are handled in order.
func (e PasswordChanged) Key() string { return e.UserID }
