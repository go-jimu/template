package domain_test

import (
	"errors"
	"testing"

	"github.com/go-jimu/template/internal/business/notification/domain"
)

// A new notification is pending with one event, and it can be sent only once.
func TestWelcomeNotificationLifecycle(t *testing.T) {
	notification, err := domain.NewWelcomeNotification(
		domain.Recipient{Address: "alice@example.com", DisplayName: "Alice"}, "message-1")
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
