package domain

import (
	"time"

	"github.com/go-jimu/components/event"
)

const (
	// EventKindUserCreated is the Kind of UserCreated.
	EventKindUserCreated event.Kind = "user.created"
	// EventKindPasswordChanged is the Kind of PasswordChanged.
	EventKindPasswordChanged event.Kind = "user.password-changed"
)

// UserCreated records that a User was registered. Its json tags are a stored
// contract (see the package doc).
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

// PasswordChanged records that a User replaced their password: the fact
// alone, without the credential. Its json tags are a stored contract (see the
// package doc).
type PasswordChanged struct {
	UserID     string    `json:"user_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

// Kind implements event.Event.
func (PasswordChanged) Kind() event.Kind { return EventKindPasswordChanged }

// Key implements event.Keyed, so the events of one User are handled in order.
func (e PasswordChanged) Key() string { return e.UserID }
