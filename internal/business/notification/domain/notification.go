// Package domain holds the WelcomeNotification Aggregate, its Domain Event,
// and its Repository.
//
// The Outbox stores Domain Events as JSON, so an event's json tags are a
// stored contract: add fields and keep existing names decodable.
package domain

import (
	"strings"
	"time"

	"github.com/go-jimu/components/event"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/samber/oops"
)

var validate = validator.New()

// Status is a WelcomeNotification's delivery state: pending, then sent.
type Status uint8

const (
	StatusPending Status = 1
	StatusSent    Status = 2
)

// Recipient is whom a notification is addressed to, in Notification's own
// language.
type Recipient struct {
	Address     string `validate:"required,email,max=254"`
	DisplayName string `validate:"required,max=64"`
}

// NewRecipient returns a Recipient with trimmed fields, or
// ErrInvalidNotification.
func NewRecipient(address, displayName string) (Recipient, error) {
	recipient := Recipient{
		Address:     strings.TrimSpace(address),
		DisplayName: strings.TrimSpace(displayName),
	}
	if err := recipient.Validate(); err != nil {
		return Recipient{}, err
	}
	return recipient, nil
}

// Validate returns ErrInvalidNotification when the Recipient breaks an
// invariant.
func (r Recipient) Validate() error {
	if err := validate.Struct(r); err != nil {
		return oops.Join(ErrInvalidNotification, err)
	}
	return nil
}

// WelcomeNotification is the Aggregate Root of one welcome owed to a newly
// registered person, requested once per Reference (the upstream message ID)
// and sent once; layers other than Infrastructure change it through its
// methods.
type WelcomeNotification struct {
	ID        string `validate:"required,uuid"`
	Recipient Recipient
	Reference string `validate:"required,max=191"`
	Status    Status `validate:"oneof=1 2"`
	Version   int
	Events    event.Collection
}

// NewWelcomeNotification creates a pending notification to a Recipient from
// NewRecipient and records WelcomeNotificationRequested, or returns
// ErrInvalidNotification.
func NewWelcomeNotification(recipient Recipient, reference string) (*WelcomeNotification, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, oops.Wrap(err)
	}
	notification := &WelcomeNotification{
		ID:        id.String(),
		Recipient: recipient,
		Reference: reference,
		Status:    StatusPending,
		Events:    event.NewCollection(),
	}
	if err := notification.Validate(); err != nil {
		return nil, err
	}
	notification.Events.Add(WelcomeNotificationRequested{
		NotificationID: notification.ID,
		OccurredAt:     time.Now().UTC(),
	})
	return notification, nil
}

// Sent reports whether the notification was delivered.
func (n *WelcomeNotification) Sent() bool { return n.Status == StatusSent }

// MarkSent records the delivery, or returns ErrAlreadySent when it was already
// recorded.
func (n *WelcomeNotification) MarkSent() error {
	if n.Sent() {
		return ErrAlreadySent
	}
	n.Status = StatusSent
	return nil
}

// Validate returns ErrInvalidNotification when the notification breaks an
// invariant.
func (n *WelcomeNotification) Validate() error {
	if err := validate.Struct(n); err != nil {
		return oops.Join(ErrInvalidNotification, err)
	}
	return nil
}
