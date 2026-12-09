package taskhandler_test

import (
	"context"
	"errors"
	"testing"

	"github.com/go-jimu/components/task"
	notificationtaskv1 "github.com/go-jimu/template/gen/notification/task/v1"
	"github.com/go-jimu/template/internal/business/notification/application"
	notificationtask "github.com/go-jimu/template/internal/business/notification/application/task"
	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/go-jimu/template/internal/business/notification/transport/taskhandler"
)

type repositoryFake struct{ stored *domain.WelcomeNotification }

func (r *repositoryFake) Get(_ context.Context, id string) (*domain.WelcomeNotification, error) {
	if r.stored == nil || r.stored.ID != id {
		return nil, domain.ErrNotificationNotFound
	}
	copied := *r.stored
	return &copied, nil
}

func (r *repositoryFake) Save(_ context.Context, n *domain.WelcomeNotification) error {
	copied := *n
	r.stored = &copied
	return nil
}

type deliveryFake struct {
	delivered int
	err       error
}

func (d *deliveryFake) DeliverWelcome(context.Context, application.Welcome) error {
	d.delivered++
	return d.err
}

func handle(t *testing.T, handler *taskhandler.SendWelcomeHandler, id string) error {
	t.Helper()
	built, err := notificationtask.NewSendWelcomeNotification(id)
	if err != nil {
		t.Fatal(err)
	}
	return handler.Handle(context.Background(), built, &notificationtaskv1.SendWelcomeNotificationTaskV1{NotificationId: id})
}

func newHandler(t *testing.T, delivery *deliveryFake) (*taskhandler.SendWelcomeHandler, string) {
	t.Helper()
	notification, err := domain.NewWelcomeNotification(domain.Recipient{Address: "alice@example.com", DisplayName: "Alice"}, "message-1")
	if err != nil {
		t.Fatal(err)
	}
	repository := &repositoryFake{stored: notification}
	app := application.NewApplication(nil, repository, nil, nil, delivery)
	return taskhandler.NewSendWelcomeHandler(app), notification.ID
}

func TestSendWelcomeHandlerDelivers(t *testing.T) {
	delivery := &deliveryFake{}
	handler, id := newHandler(t, delivery)
	if err := handle(t, handler, id); err != nil {
		t.Fatal(err)
	}
	if delivery.delivered != 1 {
		t.Fatalf("delivered = %d, want 1", delivery.delivered)
	}
}

// Intent: a task no attempt can complete is archived at once, while a failed
// delivery stays retryable.
func TestSendWelcomeHandlerOutcomes(t *testing.T) {
	unavailable := errors.New("provider unavailable")
	for name, tc := range map[string]struct {
		id        func(id string) string
		delivery  error
		permanent bool
	}{
		"no notification id":   {func(string) string { return "" }, nil, true},
		"unknown notification": {func(string) string { return "missing" }, nil, true},
		"failed delivery":      {func(id string) string { return id }, unavailable, false},
	} {
		t.Run(name, func(t *testing.T) {
			handler, id := newHandler(t, &deliveryFake{err: tc.delivery})
			err := handle(t, handler, tc.id(id))
			if err == nil || errors.Is(err, task.ErrPermanent) != tc.permanent {
				t.Fatalf("Handle() = %v, want an error that is permanent: %v", err, tc.permanent)
			}
		})
	}
}
