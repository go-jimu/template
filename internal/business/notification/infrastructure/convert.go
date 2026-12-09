package infrastructure

import (
	"errors"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/samber/oops"
)

// errCorruptNotification means a stored row does not restore a valid
// WelcomeNotification: a server fault, not the caller's invalid input.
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

func notificationFromDO(data *welcomeNotificationDO) (*domain.WelcomeNotification, error) {
	notification := &domain.WelcomeNotification{
		ID: data.ID,
		Recipient: domain.Recipient{
			Address:     data.RecipientAddress,
			DisplayName: data.RecipientName,
		},
		Reference: data.Reference,
		Status:    domain.Status(data.Status),
		Version:   data.Version,
		Events:    event.NewCollection(),
	}
	if data.Version < 1 {
		return nil, oops.With("notification_id", data.ID).With("version", data.Version).Wrap(errCorruptNotification)
	}
	// The validation error keeps its text but not its identity.
	if err := notification.Validate(); err != nil {
		return nil, oops.With("notification_id", data.ID).
			With("validation_error", err.Error()).
			Wrap(errCorruptNotification)
	}
	return notification, nil
}
