// Package taskhandler adapts the Notification context's tasks into
// Application commands.
package taskhandler

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-jimu/components/task"
	notificationtaskv1 "github.com/go-jimu/template/gen/notification/task/v1"
	"github.com/go-jimu/template/internal/business/notification/application"
	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/google/uuid"
	"github.com/samber/oops"
)

// SendWelcomeHandler delivers one Welcome Notification per task.
type SendWelcomeHandler struct {
	application *application.Application
}

// NewSendWelcomeHandler creates the SendWelcomeNotificationTaskV1 Task Handler.
func NewSendWelcomeHandler(application *application.Application) *SendWelcomeHandler {
	return &SendWelcomeHandler{application: application}
}

// Handle delivers the notification, wrapping task.ErrPermanent around an ID
// that is not a UUID or names no notification, so the worker archives the task
// instead of retrying.
func (h *SendWelcomeHandler) Handle(
	ctx context.Context,
	_ task.Task,
	payload *notificationtaskv1.SendWelcomeNotificationTaskV1,
) error {
	id, err := uuid.Parse(payload.GetNotificationId())
	if err != nil {
		return oops.Wrapf(task.ErrPermanent, "send welcome task's notification_id is not a UUID: %w", err)
	}
	err = h.application.SendWelcomeNotification(ctx, application.SendWelcomeNotification{NotificationID: id.String()})
	if errors.Is(err, domain.ErrNotificationNotFound) {
		err = fmt.Errorf("%w: %w", task.ErrPermanent, err)
	}
	return err
}
