package domain

import (
	"time"

	"github.com/go-jimu/components/event"
)

// EventKindWelcomeNotificationRequested is the Kind of
// WelcomeNotificationRequested.
const EventKindWelcomeNotificationRequested event.Kind = "notification.welcome-requested"

// WelcomeNotificationRequested records that a WelcomeNotification awaits
// delivery. It carries the identity alone: the handler reads the rest from
// the Aggregate. Its json tags are a stored contract (see the package doc).
type WelcomeNotificationRequested struct {
	NotificationID string    `json:"notification_id"`
	OccurredAt     time.Time `json:"occurred_at"`
}

// Kind implements event.Event.
func (WelcomeNotificationRequested) Kind() event.Kind { return EventKindWelcomeNotificationRequested }

// Key implements event.Keyed, so the events of one notification are handled
// in order.
func (e WelcomeNotificationRequested) Key() string { return e.NotificationID }
