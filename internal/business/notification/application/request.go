package application

import (
	"context"

	"github.com/go-jimu/template/internal/business/notification/domain"
)

// welcomeRequestConsumer names RequestWelcomeNotification among the Inbox's
// consumers: the messages it records are deduplicated under it.
const welcomeRequestConsumer = "notification.request-welcome"

// Recipient is whoever a notification is addressed to, in Notification's
// own language rather than that of the context that triggered it.
type Recipient struct {
	Address     string
	DisplayName string
}

// RequestWelcomeNotification is the command to welcome a new Recipient.
type RequestWelcomeNotification struct {
	Recipient Recipient
	// Reference identifies the upstream message that triggered the
	// notification, the same on every redelivery of it. The Inbox
	// deduplicates by it.
	Reference string
}

// RequestWelcomeNotification requests one Welcome Notification per
// Reference. A Reference the Inbox already holds is a redelivery: it returns
// nil and requests nothing. It returns domain.ErrInvalidNotification for
// data no retry can fix.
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
