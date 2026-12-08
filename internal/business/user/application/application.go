// Package application implements the User context's write-side use cases as
// methods of Application; reads live in package query.
//
// A use case that raises Domain Events runs the Aggregate's behavior first,
// outside any transaction. It then opens one Within of the Transactor for the
// writes alone: it saves the Aggregate and dispatches its drained events with
// one DispatchAll, so the Outbox records the events exactly when the
// Aggregate commits, and slow behavior such as password hashing holds no
// connection. For an update, the optimistic lock in Save rejects an Aggregate
// changed since it was loaded.
package application

import (
	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/template/internal/business/user/domain"
)

// Application is the User context's write side, called by Transport adapters.
type Application struct {
	transactor transaction.Transactor
	repository domain.Repository
	dispatcher event.Dispatcher
}

// NewApplication creates the User write side.
func NewApplication(
	transactor transaction.Transactor,
	repository domain.Repository,
	dispatcher event.Dispatcher,
) *Application {
	return &Application{
		transactor: transactor,
		repository: repository,
		dispatcher: dispatcher,
	}
}
