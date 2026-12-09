// Package eventhandler reacts to the Notification context's own Domain
// Events.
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

// WelcomeDeliveryScheduler schedules the delivery of each requested Welcome
// Notification as a task. It is a must-run handler: a request that committed
// is delivered even when the process stops before the enqueue.
//
// The Relay runs a record at least once, so Handle may enqueue the same
// notification again: the task ID, the notification ID, suppresses it while
// a delivery task is held, and a task that finds the notification sent does
// nothing.
type WelcomeDeliveryScheduler struct {
	enqueuer task.Enqueuer
}

// NewWelcomeDeliveryScheduler creates the scheduler over enqueuer.
func NewWelcomeDeliveryScheduler(enqueuer task.Enqueuer) *WelcomeDeliveryScheduler {
	return &WelcomeDeliveryScheduler{enqueuer: enqueuer}
}

// Name is the handler's stable name; it keys the handler's outbox records.
func (*WelcomeDeliveryScheduler) Name() string { return "notification.schedule-welcome-delivery" }

// Handle enqueues the delivery task. A task already held under the
// notification's ID is the work already scheduled, so it returns nil; any
// other enqueue error is retried by the Relay.
func (h *WelcomeDeliveryScheduler) Handle(ctx context.Context, requested domain.WelcomeNotificationRequested) error {
	delivery, err := notificationtask.NewSendWelcomeNotification(requested.NotificationID)
	if err != nil {
		return oops.With("notification_id", requested.NotificationID).
			Wrap(fmt.Errorf("%w: %w", outbox.ErrPermanent, err))
	}
	err = h.enqueuer.Enqueue(ctx, delivery)
	if err == nil || errors.Is(err, task.ErrDuplicate) {
		return nil
	}
	return oops.With("notification_id", requested.NotificationID).Wrap(err)
}
