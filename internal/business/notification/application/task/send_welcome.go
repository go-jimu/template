// Package task defines the Notification context's internal tasks, which
// transport/taskhandler handles.
package task

import (
	"github.com/go-jimu/components/task"
	notificationtaskv1 "github.com/go-jimu/template/gen/notification/task/v1"
	"github.com/samber/oops"
)

var SendWelcomeNotification = task.Definition{Kind: "notification.send-welcome.v1"}

// NewSendWelcomeNotification builds the delivery task under the notification's
// ID, so a notification has at most one delivery task queued at a time.
func NewSendWelcomeNotification(notificationID string) (task.Task, error) {
	built, err := task.NewProto(SendWelcomeNotification,
		&notificationtaskv1.SendWelcomeNotificationTaskV1{NotificationId: notificationID},
		task.WithID(notificationID))
	if err != nil {
		return task.Task{}, oops.With("notification_id", notificationID).Wrap(err)
	}
	return built, nil
}
