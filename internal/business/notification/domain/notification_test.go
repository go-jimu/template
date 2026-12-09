package domain_test

import (
	"errors"
	"testing"

	"github.com/go-jimu/template/internal/business/notification/domain"
)

// Intent: a requested welcome is pending and announces itself; once sent, it
// cannot be sent again.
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
