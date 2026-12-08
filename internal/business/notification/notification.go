// Package notification assembles the Notification bounded context, which
// consumes the User context's UserRegisteredV1 Integration Message.
package notification

import (
	"github.com/go-jimu/components/message"
	"github.com/go-jimu/template/internal/business/notification/application"
	"github.com/go-jimu/template/internal/business/notification/transport/messagehandler"
	"github.com/samber/oops"
	"go.uber.org/fx"
)

// Module wires the Notification bounded context.
var Module = fx.Module(
	"business.notification",
	fx.Provide(
		application.NewApplication,
		messagehandler.NewUserRegisteredHandler,
	),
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
)
