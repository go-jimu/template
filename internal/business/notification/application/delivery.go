package application

import "context"

// WelcomeDeliveryPort reaches a notification's Recipient, such as through an
// email provider.
type WelcomeDeliveryPort interface {
	// DeliverWelcome may run again for one NotificationID after a failed save,
	// so adapters pass NotificationID to the provider as its deduplication key.
	DeliverWelcome(ctx context.Context, welcome Welcome) error
}

// Welcome is one Welcome Notification to deliver.
type Welcome struct {
	NotificationID string
	Recipient      Recipient
}

// SendWelcomeNotification is the command to deliver one requested notification.
type SendWelcomeNotification struct {
	NotificationID string
}

// SendWelcomeNotification delivers a pending notification and records it as
// sent, returning nil for one already sent.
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
	if err = notification.MarkSent(); err != nil {
		return err
	}
	return a.repository.Save(ctx, notification)
}
