package domain_test

import (
	"errors"
	"testing"

	"github.com/go-jimu/template/internal/business/notification/domain"
)

// A new notification is pending with one event, and it can be sent only once.
func TestWelcomeNotificationLifecycle(t *testing.T) {
	recipient, err := domain.NewRecipient("alice@example.com", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	notification, err := domain.NewWelcomeNotification(recipient, "message-1")
	if err != nil {
		t.Fatal(err)
	}
	events := notification.Events.Drain()
	if notification.Sent() || len(events) != 1 {
		t.Fatalf("sent = %v, events = %d, want pending with one event", notification.Sent(), len(events))
	}
	if err = notification.MarkSent(); err != nil || !notification.Sent() {
		t.Fatalf("MarkSent() = %v, want sent", err)
	}
	if err = notification.MarkSent(); !errors.Is(err, domain.ErrAlreadySent) {
		t.Fatalf("second MarkSent() = %v, want %v", err, domain.ErrAlreadySent)
	}
}

// A Recipient is trimmed, and one without a valid address or a name is
// ErrInvalidNotification.
func TestNewRecipient(t *testing.T) {
	recipient, err := domain.NewRecipient("  alice@example.com ", " Alice ")
	if err != nil {
		t.Fatal(err)
	}
	if recipient.Address != "alice@example.com" || recipient.DisplayName != "Alice" {
		t.Fatalf("NewRecipient() = %+v, want trimmed fields", recipient)
	}
	for _, tc := range []struct{ name, address, displayName string }{
		{"invalid address", "not-an-email", "Alice"},
		{"blank name", "alice@example.com", "  "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := domain.NewRecipient(tc.address, tc.displayName); !errors.Is(err, domain.ErrInvalidNotification) {
				t.Fatalf("NewRecipient() error = %v, want %v", err, domain.ErrInvalidNotification)
			}
		})
	}
}
