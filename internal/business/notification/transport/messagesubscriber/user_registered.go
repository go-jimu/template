// Package messagesubscriber adapts Integration Messages into Notification commands.
package messagesubscriber

import (
	"context"
	"fmt"

	"github.com/go-jimu/components/message"
	userintegrationv1 "github.com/go-jimu/template/gen/user/integration/v1"
	"github.com/go-jimu/template/internal/business/notification/application"
	"github.com/samber/oops"
)

// UserRegisteredSubscriber demonstrates a receiving-context Integration Message
// boundary. The Notification module binds Handle with message.Bind, which
// registers the UserRegisteredV1 payload and hands Handle only that type.
type UserRegisteredSubscriber struct {
	application *application.Application
}

// NewUserRegisteredSubscriber creates the Notification Integration Message subscriber.
func NewUserRegisteredSubscriber(
	application *application.Application,
) *UserRegisteredSubscriber {
	return &UserRegisteredSubscriber{application: application}
}

// Handle validates the published payload before translating it into local work.
// A payload that breaks the published contract fails the same way on every
// delivery, so that error wraps message.ErrPermanent and the consumer does
// not retry it. An application error stays retryable.
func (s *UserRegisteredSubscriber) Handle(
	ctx context.Context,
	integrationMessage message.Message,
	payload *userintegrationv1.UserRegisteredV1,
) error {
	if payload.GetUserId() == "" || payload.GetName() == "" || payload.GetEmail() == "" {
		return oops.With("message_id", integrationMessage.ID()).
			With("message_kind", string(integrationMessage.Kind())).
			With("user_id", payload.GetUserId()).
			Wrapf(message.ErrPermanent, "invalid user registered payload")
	}
	if payload.GetOccurredAt() == nil {
		return oops.With("message_id", integrationMessage.ID()).
			With("message_kind", string(integrationMessage.Kind())).
			With("user_id", payload.GetUserId()).
			Wrapf(message.ErrPermanent, "user registered occurrence time is required")
	}
	if err := payload.GetOccurredAt().CheckValid(); err != nil {
		return oops.With("message_id", integrationMessage.ID()).
			With("message_kind", string(integrationMessage.Kind())).
			With("user_id", payload.GetUserId()).
			Wrap(fmt.Errorf("%w: %w", message.ErrPermanent, err))
	}
	// Translate User's published language into Notification's own. The message
	// ID stays the same on redelivery, so it is the Reference.
	if err := s.application.SendWelcomeNotification(ctx, application.SendWelcomeNotification{
		Recipient: application.Recipient{
			Address:     payload.GetEmail(),
			DisplayName: payload.GetName(),
		},
		Reference: integrationMessage.ID(),
	}); err != nil {
		return oops.With("message_id", integrationMessage.ID()).
			With("message_kind", string(integrationMessage.Kind())).
			With("user_id", payload.GetUserId()).
			Wrap(err)
	}
	return nil
}
