package domain_test

import (
	"errors"
	"testing"

	"github.com/go-jimu/template/internal/business/notification/domain"
)

var alice = domain.Recipient{Address: " alice@example.com ", DisplayName: "Alice"}

// Intent: a requested welcome is pending, trimmed, and announces itself
// with its identity alone.
func TestNewWelcomeNotificationIsPendingAndRecordsTheRequest(t *testing.T) {
	notification, err := domain.NewWelcomeNotification(alice, "message-1")
	if err != nil {
		t.Fatal(err)
	}
	if notification.Sent() || notification.Recipient.Address != "alice@example.com" {
		t.Fatalf("notification = %#v, want pending with a trimmed address", notification)
	}
	events := notification.Events.Drain()
	requested, ok := events[0].(domain.WelcomeNotificationRequested)
	if len(events) != 1 || !ok || requested.NotificationID != notification.ID || requested.OccurredAt.IsZero() {
		t.Fatalf("events = %#v, want one WelcomeNotificationRequested of the notification", events)
	}
}

func TestNewWelcomeNotificationRejectsInvalidData(t *testing.T) {
	for name, tc := range map[string]struct {
		recipient domain.Recipient
		reference string
	}{
		"invalid address": {domain.Recipient{Address: "not-an-address", DisplayName: "Alice"}, "message-1"},
		"no display name": {domain.Recipient{Address: "alice@example.com"}, "message-1"},
		"no reference":    {alice, ""},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := domain.NewWelcomeNotification(tc.recipient, tc.reference); !errors.Is(err, domain.ErrInvalidNotification) {
				t.Fatalf("error = %v, want %v", err, domain.ErrInvalidNotification)
			}
		})
	}
}

// Intent: a notification is sent once; marking it again is refused, so a
// repeated delivery attempt cannot pass for a first one.
func TestMarkSentIsFinal(t *testing.T) {
	notification, err := domain.NewWelcomeNotification(alice, "message-1")
	if err != nil {
		t.Fatal(err)
	}
	if err = notification.MarkSent(); err != nil || !notification.Sent() {
		t.Fatalf("MarkSent() = %v, sent = %v, want sent", err, notification.Sent())
	}
	if err = notification.MarkSent(); !errors.Is(err, domain.ErrAlreadySent) {
		t.Fatalf("second MarkSent() = %v, want %v", err, domain.ErrAlreadySent)
	}
}
