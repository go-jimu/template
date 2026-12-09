package messagehandler_test

import (
	"context"
	"testing"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/message/inbox/inboxtest"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/components/transaction/transactiontest"
	"github.com/go-jimu/template/internal/business/notification/application"
	"github.com/go-jimu/template/internal/business/notification/domain"
)

type repositoryFake struct{ saved []domain.WelcomeNotification }

func (*repositoryFake) Get(context.Context, string) (*domain.WelcomeNotification, error) {
	return nil, domain.ErrNotificationNotFound
}

func (r *repositoryFake) Save(_ context.Context, n *domain.WelcomeNotification) error {
	r.saved = append(r.saved, *n)
	return nil
}

type discardingDispatcher struct{}

func (discardingDispatcher) Dispatch(context.Context, event.Event) error      { return nil }
func (discardingDispatcher) DispatchAll(context.Context, []event.Event) error { return nil }
func (discardingDispatcher) Close(context.Context) error                      { return nil }

// newApplication builds the real Application over an in-memory Inbox and a
// recording Repository.
func newApplication(t *testing.T) (*application.Application, *repositoryFake) {
	t.Helper()
	manager, err := transaction.NewManager(new(transactiontest.Driver))
	if err != nil {
		t.Fatal(err)
	}
	messages, err := inbox.New(&inboxtest.Store{Manager: manager}, manager)
	if err != nil {
		t.Fatal(err)
	}
	repository := &repositoryFake{}
	return application.NewApplication(manager, repository, discardingDispatcher{}, messages, nil), repository
}
