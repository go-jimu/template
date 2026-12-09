package application

import (
	"context"
	"errors"

	"github.com/go-jimu/template/internal/business/notification/domain"
)

// WelcomeDeliveryPort hands a Welcome Notification to whatever reaches its
// Recipient, such as an email provider.
type WelcomeDeliveryPort interface {
	// DeliverWelcome delivers welcome. It may be called more than once for
	// one NotificationID, when a delivery succeeded but recording it did not:
	// the adapter passes NotificationID to its provider as the deduplication
	// key.
	DeliverWelcome(ctx context.Context, welcome Welcome) error
}

// Welcome is one Welcome Notification to deliver.
type Welcome struct {
	NotificationID string
	Recipient      Recipient
}

// SendWelcomeNotification is the command to deliver one requested Welcome
// Notification.
type SendWelcomeNotification struct {
	NotificationID string
}

// SendWelcomeNotification delivers the notification and records it as sent.
// One already sent returns nil without delivering again, so a repeated task
// changes nothing. It returns domain.ErrNotificationNotFound for an unknown
// ID, the delivery's error, or domain.ErrConcurrentModification when another
// run recorded it first.
func (a *Application) SendWelcomeNotification(ctx context.Context, cmd SendWelcomeNotification) error {
	notification, err := a.repository.Get(ctx, cmd.NotificationID)
	if err != nil {
		return err
	}
	if notification.Sent() {
		return nil
	}
	if err = a.delivery.DeliverWelcome(ctx, Welcome{
		NotificationID: notification.ID,
		Recipient: Recipient{
			Address:     notification.Recipient.Address,
			DisplayName: notification.Recipient.DisplayName,
		},
	}); err != nil {
		return err
	}
	if err = notification.MarkSent(); errors.Is(err, domain.ErrAlreadySent) {
		return nil
	}
	return a.repository.Save(ctx, notification)
}
