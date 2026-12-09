package task_test

import (
	"testing"

	"github.com/go-jimu/components/task"
	notificationtaskv1 "github.com/go-jimu/template/gen/notification/task/v1"
	notificationtask "github.com/go-jimu/template/internal/business/notification/application/task"
)

func TestNewSendWelcomeNotification(t *testing.T) {
	built, err := notificationtask.NewSendWelcomeNotification("notification-1")
	if err != nil {
		t.Fatal(err)
	}
	if built.Kind() != notificationtask.SendWelcomeNotification.Kind || built.ID() != "notification-1" {
		t.Fatalf("task kind/id = %q/%q", built.Kind(), built.ID())
	}
	var payload notificationtaskv1.SendWelcomeNotificationTaskV1
	if err = task.DecodeProto(built, &payload); err != nil || payload.GetNotificationId() != "notification-1" {
		t.Fatalf("payload = %v, %v", payload.GetNotificationId(), err)
	}
}
