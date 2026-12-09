// Package application implements the Notification use cases, which run in
// this order:
//
//  1. RequestWelcomeNotification creates and saves the notification and its
//     event in one transaction with the Inbox record of the upstream message,
//     after its deduplication, so a redelivered message changes nothing.
//  2. The Outbox runs eventhandler.WelcomeDeliveryScheduler, which enqueues
//     the delivery task.
//  3. The task calls SendWelcomeNotification, which delivers through
//     WelcomeDeliveryPort and records the notification as sent.
package application

import (
	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/template/internal/business/notification/domain"
)

// Application holds the Notification use cases.
type Application struct {
	transactor transaction.Transactor
	repository domain.Repository
	dispatcher event.Dispatcher
	inbox      *inbox.Inbox
	delivery   WelcomeDeliveryPort
}

// NewApplication creates the use cases; inbox, repository, and dispatcher must
// use transactor's database so they commit together.
func NewApplication(
	transactor transaction.Transactor,
	repository domain.Repository,
	dispatcher event.Dispatcher,
	inbox *inbox.Inbox,
	delivery WelcomeDeliveryPort,
) *Application {
	return &Application{
		transactor: transactor,
		repository: repository,
		dispatcher: dispatcher,
		inbox:      inbox,
		delivery:   delivery,
	}
}
