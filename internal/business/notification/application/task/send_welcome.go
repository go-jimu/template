// Package task defines the Notification context's internal tasks, which
// transport/taskhandler handles.
package task

import (
	"github.com/go-jimu/components/task"
	notificationtaskv1 "github.com/go-jimu/template/gen/notification/task/v1"
)

var SendWelcomeNotification = task.Definition{Kind: "notification.send-welcome.v1"}

// NewSendWelcomeNotification builds the delivery task under the notification's
// ID, so a notification has at most one delivery task queued at a time.
func NewSendWelcomeNotification(notificationID string) (task.Task, error) {
	return task.NewProto(SendWelcomeNotification,
		&notificationtaskv1.SendWelcomeNotificationTaskV1{NotificationId: notificationID},
		task.WithID(notificationID))
}
