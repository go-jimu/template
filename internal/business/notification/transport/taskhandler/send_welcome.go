// Package taskhandler adapts the Notification context's internal tasks into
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
	"github.com/samber/oops"
)

// SendWelcomeHandler delivers one Welcome Notification per task. The
// Notification module binds Handle with task.Bind, which registers the
// payload type and hands Handle only that type.
type SendWelcomeHandler struct {
	application *application.Application
}

// NewSendWelcomeHandler creates the SendWelcomeNotificationTaskV1 handler.
func NewSendWelcomeHandler(application *application.Application) *SendWelcomeHandler {
	return &SendWelcomeHandler{application: application}
}

// Handle delegates once to Application.SendWelcomeNotification. A task
// without a notification ID, or naming none that exists, fails the same way
// on every attempt, so its error wraps task.ErrPermanent and the worker
// archives it at once; any other error, such as a failed delivery, is
// retried by the worker.
func (h *SendWelcomeHandler) Handle(
	ctx context.Context,
	_ task.Task,
	payload *notificationtaskv1.SendWelcomeNotificationTaskV1,
) error {
	id := payload.GetNotificationId()
	if id == "" {
		return oops.Wrapf(task.ErrPermanent, "send welcome task has no notification_id")
	}
	err := h.application.SendWelcomeNotification(ctx, application.SendWelcomeNotification{NotificationID: id})
	if errors.Is(err, domain.ErrNotificationNotFound) {
		err = fmt.Errorf("%w: %w", task.ErrPermanent, err)
	}
	if err != nil {
		return oops.With("notification_id", id).Wrap(err)
	}
	return nil
}
