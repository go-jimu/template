package infrastructure

import (
	"errors"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/samber/oops"
)

// errCorruptNotification marks a structurally broken stored row, a server
// fault rather than invalid input.
var errCorruptNotification = errors.New("stored welcome notification is invalid")

func notificationToDO(notification *domain.WelcomeNotification) *welcomeNotificationDO {
	return &welcomeNotificationDO{
		ID:               notification.ID,
		RecipientAddress: notification.Recipient.Address,
		RecipientName:    notification.Recipient.DisplayName,
		Reference:        notification.Reference,
		Status:           uint8(notification.Status),
		Version:          notification.Version,
	}
}

// notificationFromDO restores a WelcomeNotification, checking only the row's
// structure (an ID, a known status, version >= 1): business invariants held
// when the row was written, and tightening one for stored rows is a data
// migration.
func notificationFromDO(data *welcomeNotificationDO) (*domain.WelcomeNotification, error) {
	status := domain.Status(data.Status)
	if data.ID == "" || (status != domain.StatusPending && status != domain.StatusSent) || data.Version < 1 {
		return nil, oops.With("notification_id", data.ID, "status", data.Status, "version", data.Version).
			Wrap(errCorruptNotification)
	}
	return &domain.WelcomeNotification{
		ID: data.ID,
		Recipient: domain.Recipient{
			Address:     data.RecipientAddress,
			DisplayName: data.RecipientName,
		},
		Reference: data.Reference,
		Status:    status,
		Version:   data.Version,
		Events:    event.NewCollection(),
	}, nil
}
