// Package task defines the Notification context's internal tasks: their
// kinds and how to build them. transport/taskhandler handles them.
package task

import (
	"github.com/go-jimu/components/task"
	notificationtaskv1 "github.com/go-jimu/template/gen/notification/task/v1"
)

// SendWelcomeNotification delivers one requested Welcome Notification.
var SendWelcomeNotification = task.Definition{Kind: "notification.send-welcome.v1"}

// NewSendWelcomeNotification builds the task delivering notificationID. Its
// task ID is the notification ID, so a notification has at most one delivery
// task scheduled, running, or failed at a time.
func NewSendWelcomeNotification(notificationID string) (task.Task, error) {
	return task.NewProto(SendWelcomeNotification,
		&notificationtaskv1.SendWelcomeNotificationTaskV1{NotificationId: notificationID},
		task.WithID(notificationID))
}
