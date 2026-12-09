package eventhandler_test

import (
	"context"
	"errors"
	"testing"

	"github.com/go-jimu/components/task"
	"github.com/go-jimu/template/internal/business/notification/application/eventhandler"
	notificationtask "github.com/go-jimu/template/internal/business/notification/application/task"
	"github.com/go-jimu/template/internal/business/notification/domain"
)

type enqueuerFake struct {
	enqueued []task.Task
	err      error
}

func (e *enqueuerFake) Enqueue(_ context.Context, t task.Task, _ ...task.EnqueueOption) error {
	e.enqueued = append(e.enqueued, t)
	return e.err
}

var requested = domain.WelcomeNotificationRequested{NotificationID: "notification-1"}

func TestWelcomeDeliverySchedulerEnqueuesTheDelivery(t *testing.T) {
	enqueuer := &enqueuerFake{}
	if err := eventhandler.NewWelcomeDeliveryScheduler(enqueuer).Handle(context.Background(), requested); err != nil {
		t.Fatal(err)
	}
	if len(enqueuer.enqueued) != 1 || enqueuer.enqueued[0].Kind() != notificationtask.SendWelcomeNotification.Kind ||
		enqueuer.enqueued[0].ID() != "notification-1" {
		t.Fatalf("enqueued = %v, want one delivery task under the notification ID", enqueuer.enqueued)
	}
}

// Intent: a rerun of the record finds the delivery already scheduled and
// succeeds, so the Relay does not retry it forever.
func TestWelcomeDeliverySchedulerTreatsAHeldTaskAsScheduled(t *testing.T) {
	enqueuer := &enqueuerFake{err: task.ErrDuplicate}
	if err := eventhandler.NewWelcomeDeliveryScheduler(enqueuer).Handle(context.Background(), requested); err != nil {
		t.Fatalf("Handle() = %v, want nil", err)
	}
}

func TestWelcomeDeliverySchedulerReturnsEnqueueFailures(t *testing.T) {
	unavailable := errors.New("redis unavailable")
	err := eventhandler.NewWelcomeDeliveryScheduler(&enqueuerFake{err: unavailable}).Handle(context.Background(), requested)
	if !errors.Is(err, unavailable) {
		t.Fatalf("Handle() = %v, want %v", err, unavailable)
	}
}
