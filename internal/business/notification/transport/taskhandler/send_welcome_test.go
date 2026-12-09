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

type deliveryFake struct{ delivered int }

func (d *deliveryFake) DeliverWelcome(context.Context, application.Welcome) error {
	d.delivered++
	return nil
}

// Intent: a task delivers its notification, and one naming no notification
// fails permanently, so the worker archives it instead of retrying.
func TestSendWelcomeHandler(t *testing.T) {
	notification, err := domain.NewWelcomeNotification(
		domain.Recipient{Address: "alice@example.com", DisplayName: "Alice"}, "message-1")
	if err != nil {
		t.Fatal(err)
	}
	delivery := &deliveryFake{}
	app := application.NewApplication(nil, &repositoryFake{stored: notification}, nil, nil, delivery)
	handler := taskhandler.NewSendWelcomeHandler(app)
	handle := func(id string) error {
		built, err := notificationtask.NewSendWelcomeNotification(id)
		if err != nil {
			t.Fatal(err)
		}
		return handler.Handle(context.Background(), built,
			&notificationtaskv1.SendWelcomeNotificationTaskV1{NotificationId: id})
	}

	if err = handle(notification.ID); err != nil || delivery.delivered != 1 {
		t.Fatalf("Handle() = %v, delivered = %d, want one delivery", err, delivery.delivered)
	}
	if err = handle("missing"); !errors.Is(err, task.ErrPermanent) {
		t.Fatalf("Handle(missing) = %v, want %v", err, task.ErrPermanent)
	}
}
