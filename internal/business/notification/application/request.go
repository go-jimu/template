package application

import (
	"context"

	"github.com/go-jimu/template/internal/business/notification/domain"
)

const welcomeRequestConsumer = "notification.request-welcome"

// Recipient is whom a notification is addressed to.
type Recipient struct {
	Address     string
	DisplayName string
}

// RequestWelcomeNotification is the command to welcome a new Recipient;
// Reference is the upstream message ID, the Inbox's deduplication key.
type RequestWelcomeNotification struct {
	Recipient Recipient
	Reference string
}

// RequestWelcomeNotification requests one notification per Reference, returning
// nil for a redelivery and domain.ErrInvalidNotification for invalid data.
func (a *Application) RequestWelcomeNotification(ctx context.Context, cmd RequestWelcomeNotification) error {
	notification, err := domain.NewWelcomeNotification(domain.Recipient{
		Address:     cmd.Recipient.Address,
		DisplayName: cmd.Recipient.DisplayName,
	}, cmd.Reference)
	if err != nil {
		return err
	}
	return a.transactor.Within(ctx, func(ctx context.Context) error {
		_, err := a.inbox.JoinTx(ctx, welcomeRequestConsumer, cmd.Reference, func(ctx context.Context) error {
			if err := a.repository.Save(ctx, notification); err != nil {
				return err
			}
			return a.dispatcher.DispatchAll(ctx, notification.Events.Drain())
		})
		return err
	})
}
