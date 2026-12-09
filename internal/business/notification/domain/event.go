package domain

import (
	"time"

	"github.com/go-jimu/components/event"
)

const EventKindWelcomeNotificationRequested event.Kind = "notification.welcome-requested"

// WelcomeNotificationRequested records that a WelcomeNotification awaits
// delivery; it carries only the ID, and Event Handlers load the Aggregate.
type WelcomeNotificationRequested struct {
	NotificationID string    `json:"notification_id"`
	OccurredAt     time.Time `json:"occurred_at"`
}

// Kind implements event.Event.
func (WelcomeNotificationRequested) Kind() event.Kind { return EventKindWelcomeNotificationRequested }

// Key implements event.Keyed, so one notification's events are handled in
// order.
func (e WelcomeNotificationRequested) Key() string { return e.NotificationID }
