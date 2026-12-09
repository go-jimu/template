// Package notification wires the Notification bounded context, which turns
// UserRegisteredV1 into a Welcome Notification and delivers it through a
// task.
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

// Module provides the context and binds its must-run Event Handlers, Message
// Handlers, and Task Handlers.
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
	fx.Invoke(func(relay *outbox.Outbox, scheduler *eventhandler.WelcomeDeliveryScheduler) error {
		return outbox.Bind(relay, eventhandler.WelcomeDeliverySchedulerName, scheduler.Handle)
	}),
	fx.Invoke(func(
		payloads *message.PayloadRegistry,
		registry message.Subscriber,
		handler *messagehandler.UserRegisteredHandler,
	) error {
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
		if err := task.Bind(schemas, registrar, notificationtask.SendWelcomeNotification, handler.Handle); err != nil {
			return oops.With("operation", "task.handler.bind").
				Wrap(err)
		}
		return nil
	}),
)
