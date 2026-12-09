package infrastructure

import (
	"errors"
	"testing"

	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/google/uuid"
)

// A row restores with its stored recipient even when it no longer validates,
// and a structurally broken row is errCorruptNotification, never
// domain.ErrInvalidNotification.
func TestNotificationFromDO(t *testing.T) {
	valid := welcomeNotificationDO{
		ID:               uuid.Must(uuid.NewV7()).String(),
		RecipientAddress: "legacy-address",
		RecipientName:    "Alice",
		Reference:        "message-1",
		Status:           uint8(domain.StatusSent),
		Version:          2,
	}
	notification, err := notificationFromDO(&valid)
	if err != nil {
		t.Fatal(err)
	}
	if notification.Recipient.Address != valid.RecipientAddress || !notification.Sent() || notification.Version != 2 {
		t.Fatalf("restored notification = %#v", notification)
	}
	if events := notification.Events.Drain(); len(events) != 0 {
		t.Fatalf("restored event count = %d, want 0", len(events))
	}

	for _, tc := range []struct {
		name   string
		mutate func(*welcomeNotificationDO)
	}{
		{"no id", func(data *welcomeNotificationDO) { data.ID = "" }},
		{"unknown status", func(data *welcomeNotificationDO) { data.Status = 9 }},
		{"invalid version", func(data *welcomeNotificationDO) { data.Version = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := valid
			tc.mutate(&data)
			_, err := notificationFromDO(&data)
			if !errors.Is(err, errCorruptNotification) || errors.Is(err, domain.ErrInvalidNotification) {
				t.Fatalf("notificationFromDO() error = %v, want only %v", err, errCorruptNotification)
			}
		})
	}
}
