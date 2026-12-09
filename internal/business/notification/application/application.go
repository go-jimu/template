// Package application implements the Notification context's use cases: it
// requests a Welcome Notification once per upstream registration, and
// delivers each requested one once.
//
// RequestWelcomeNotification runs in one Within of the Transactor: the Inbox
// records the upstream message there, beside the notification and its event,
// so a redelivered message changes nothing. Delivery leaves the transaction:
// the Outbox runs a must-run handler that enqueues a task, and the task calls
// SendWelcomeNotification.
package application

import (
	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/template/internal/business/notification/domain"
)

// Application holds the Notification use cases, called by Transport
// adapters.
type Application struct {
	transactor transaction.Transactor
	repository domain.Repository
	dispatcher event.Dispatcher
	inbox      *inbox.Inbox
	delivery   WelcomeDeliveryPort
}

// NewApplication creates the Notification use cases. The Inbox, the
// Repository, and the dispatcher must be on transactor's database, so the
// message record, the notification, and its event commit together.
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
