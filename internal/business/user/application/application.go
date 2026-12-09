// Package application holds the User context's write-side use cases as
// methods of Application; reads live in package query.
//
// A use case runs the Aggregate's behavior outside any transaction, so slow
// work such as password hashing holds no connection. It then saves the
// Aggregate and dispatches its drained events in one Within, so the Outbox
// records the events exactly when the Aggregate commits. A use case keyed by
// a client request ID runs those writes in idempotency.DoWithin instead,
// which commits the request's replay snapshot with them.
package application

import (
	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/template/internal/business/user/domain"
)

// Application is the User context's write side, called by Transport adapters.
type Application struct {
	transactor transaction.Transactor
	repository domain.Repository
	dispatcher event.Dispatcher
	guard      *idempotency.Guard
}

// NewApplication creates the write side; guard runs on transactor's database, so a request's snapshot commits with its writes.
func NewApplication(
	transactor transaction.Transactor,
	repository domain.Repository,
	dispatcher event.Dispatcher,
	guard *idempotency.Guard,
) *Application {
	return &Application{
		transactor: transactor,
		repository: repository,
		dispatcher: dispatcher,
		guard:      guard,
	}
}
