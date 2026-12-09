// Package notification assembles the Notification bounded context, which
// consumes the User context's UserRegisteredV1 Integration Message into a
// Welcome Notification and delivers it through a task.
package notification

import (
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/message"
	"github.com/go-jimu/components/task"
	"github.com/go-jimu/template/internal/business/notification/application"
	"github.com/go-jimu/template/internal/business/notification/application/eventhandler"
	notificationtask "github.com/go-jimu/template/internal/business/notification/application/task"
	"github.com/go-jimu/template/internal/business/notification/infrastructure"
	"github.com/go-jimu/template/internal/business/notification/transport/messagehandler"
	"github.com/go-jimu/template/internal/business/notification/transport/taskhandler"
	"github.com/samber/oops"
	"go.uber.org/fx"
)

// Module wires the Notification bounded context.
var Module = fx.Module(
	"business.notification",
	fx.Provide(
		infrastructure.NewNotificationRepository,
		infrastructure.NewLogDelivery,
		application.NewApplication,
		eventhandler.NewWelcomeDeliveryScheduler,
		messagehandler.NewUserRegisteredHandler,
		taskhandler.NewSendWelcomeHandler,
	),
	// Bind the must-run handler to the Outbox under its stable Name;
	// outbox.Bind also registers its event type.
	fx.Invoke(func(relay *outbox.Outbox, scheduler *eventhandler.WelcomeDeliveryScheduler) error {
		return outbox.Bind(relay, scheduler.Name(), scheduler.Handle)
	}),
	fx.Invoke(func(
		payloads *message.PayloadRegistry,
		registry message.Subscriber,
		handler *messagehandler.UserRegisteredHandler,
	) error {
		// Bind registers the payload type and subscribes the typed handler.
		if err := message.Bind(payloads, registry, handler.Handle); err != nil {
			return oops.With("operation", "message.handler.bind").
				Wrap(err)
		}
		return nil
	}),
	fx.Invoke(func(
		schemas *task.SchemaRegistry,
		registrar task.Registrar,
		handler *taskhandler.SendWelcomeHandler,
	) error {
		// Bind registers the payload type and the typed handler.
		if err := task.Bind(schemas, registrar, notificationtask.SendWelcomeNotification, handler.Handle); err != nil {
			return oops.With("operation", "task.handler.bind").
				Wrap(err)
		}
		return nil
	}),
)
