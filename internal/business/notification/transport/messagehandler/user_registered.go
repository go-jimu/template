// Package messagehandler adapts Integration Messages into Notification commands.
package messagehandler

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-jimu/components/message"
	userintegrationv1 "github.com/go-jimu/template/gen/user/integration/v1"
	"github.com/go-jimu/template/internal/business/notification/application"
	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/samber/oops"
)

// UserRegisteredHandler turns UserRegisteredV1 into a Welcome Notification
// request. The Notification module binds Handle with message.Bind, which
// registers the payload type and hands Handle only that type.
type UserRegisteredHandler struct {
	application *application.Application
}

// NewUserRegisteredHandler creates the UserRegisteredV1 Message Handler.
func NewUserRegisteredHandler(
	application *application.Application,
) *UserRegisteredHandler {
	return &UserRegisteredHandler{application: application}
}

// Handle validates the payload and delegates once to
// Application.RequestWelcomeNotification. A payload that breaks the published
// contract, or a recipient Notification rejects, fails the same way on every
// delivery, so its error wraps message.ErrPermanent and the consumer drops it
// at once; any other Application error stays retryable.
func (s *UserRegisteredHandler) Handle(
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
	// Translate User's published language into Notification's own; the message
	// ID, the same on every redelivery, is the Reference.
	err := s.application.RequestWelcomeNotification(ctx, application.RequestWelcomeNotification{
		Recipient: application.Recipient{
			Address:     payload.GetEmail(),
			DisplayName: payload.GetName(),
		},
		Reference: integrationMessage.ID(),
	})
	if errors.Is(err, domain.ErrInvalidNotification) {
		err = fmt.Errorf("%w: %w", message.ErrPermanent, err)
	}
	if err != nil {
		return oops.With("message_id", integrationMessage.ID()).
			With("message_kind", string(integrationMessage.Kind())).
			With("user_id", payload.GetUserId()).
			Wrap(err)
	}
	return nil
}
