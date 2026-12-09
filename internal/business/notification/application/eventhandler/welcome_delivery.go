// Package eventhandler reacts to the Notification context's Domain Events.
package eventhandler

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/task"
	notificationtask "github.com/go-jimu/template/internal/business/notification/application/task"
	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/samber/oops"
)

// WelcomeDeliverySchedulerName keys WelcomeDeliveryScheduler's Outbox records;
// renaming it orphans the records still pending under the old name.
const WelcomeDeliverySchedulerName = "notification.schedule-welcome-delivery"

// WelcomeDeliveryScheduler is the must-run Event Handler that enqueues each
// requested notification's delivery task.
type WelcomeDeliveryScheduler struct {
	enqueuer task.Enqueuer
}

// NewWelcomeDeliveryScheduler creates the scheduler.
func NewWelcomeDeliveryScheduler(enqueuer task.Enqueuer) *WelcomeDeliveryScheduler {
	return &WelcomeDeliveryScheduler{enqueuer: enqueuer}
}

// Handle enqueues the delivery task, treating task.ErrDuplicate as already
// scheduled.
func (h *WelcomeDeliveryScheduler) Handle(ctx context.Context, requested domain.WelcomeNotificationRequested) error {
	delivery, err := notificationtask.NewSendWelcomeNotification(requested.NotificationID)
	if err != nil {
		return fmt.Errorf("%w: %w", outbox.ErrPermanent, err)
	}
	err = h.enqueuer.Enqueue(ctx, delivery)
	if err == nil || errors.Is(err, task.ErrDuplicate) {
		return nil
	}
	return oops.With("notification_id", requested.NotificationID).Wrap(err)
}
