// Package domain holds the Notification context's WelcomeNotification
// Aggregate, its Domain Event, and its write Repository.
//
// The Outbox stores a Domain Event as JSON until the Relay runs its records,
// so an event's json tags are a contract: add fields, and keep existing names
// decodable.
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

// Status is where a WelcomeNotification is in its delivery.
type Status uint8

const (
	// StatusPending means the notification waits for delivery.
	StatusPending Status = 1
	// StatusSent means the notification was delivered; it is final.
	StatusSent Status = 2
)

// Recipient is whoever a notification is addressed to, in Notification's own
// language rather than that of the context that triggered it.
type Recipient struct {
	Address     string `validate:"required,email,max=254"`
	DisplayName string `validate:"required,max=64"`
}

// WelcomeNotification is the Aggregate Root of one welcome owed to a newly
// registered person: requested once per upstream registration, then sent
// once. Its fields are exported for Infrastructure's explicit conversion;
// other layers change it through its methods.
type WelcomeNotification struct {
	ID        string `validate:"required,uuid"`
	Recipient Recipient
	// Reference identifies the upstream fact that requested the
	// notification, such as the registration's message ID.
	Reference string `validate:"required,max=191"`
	Status    Status `validate:"oneof=1 2"`
	Version   int
	Events    event.Collection
}

// NewWelcomeNotification requests a welcome for recipient, pending delivery,
// and records WelcomeNotificationRequested. It trims the recipient's fields
// and returns ErrInvalidNotification for invalid data.
func NewWelcomeNotification(recipient Recipient, reference string) (*WelcomeNotification, error) {
	notification := &WelcomeNotification{
		ID: uuid.Must(uuid.NewV7()).String(),
		Recipient: Recipient{
			Address:     strings.TrimSpace(recipient.Address),
			DisplayName: strings.TrimSpace(recipient.DisplayName),
		},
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

// MarkSent records the delivery. It returns ErrAlreadySent, leaving the
// notification unchanged, when it was already delivered.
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
		return oops.With("validation_error", err.Error()).Wrap(ErrInvalidNotification)
	}
	return nil
}
