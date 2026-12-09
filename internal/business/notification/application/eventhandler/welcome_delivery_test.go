package eventhandler_test

import (
	"context"
	"testing"

	"github.com/go-jimu/components/task"
	notificationtaskv1 "github.com/go-jimu/template/gen/notification/task/v1"
	"github.com/go-jimu/template/internal/business/notification/application/eventhandler"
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

// Intent: the delivery task is enqueued under the notification's ID, and a
// task already held under it counts as scheduled, so the Relay stops.
func TestWelcomeDeliverySchedulerEnqueuesOncePerNotification(t *testing.T) {
	enqueuer := &enqueuerFake{err: task.ErrDuplicate}
	requested := domain.WelcomeNotificationRequested{NotificationID: "notification-1"}
	if err := eventhandler.NewWelcomeDeliveryScheduler(enqueuer).Handle(context.Background(), requested); err != nil {
		t.Fatalf("Handle() = %v, want nil", err)
	}
	var payload notificationtaskv1.SendWelcomeNotificationTaskV1
	if len(enqueuer.enqueued) != 1 || enqueuer.enqueued[0].ID() != "notification-1" ||
		task.DecodeProto(enqueuer.enqueued[0], &payload) != nil || payload.GetNotificationId() != "notification-1" {
		t.Fatalf("enqueued = %v, want one task for notification-1", enqueuer.enqueued)
	}
}
