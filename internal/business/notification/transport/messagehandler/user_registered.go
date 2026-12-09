// Package messagehandler adapts Integration Messages into Notification
// commands.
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
// request, using the message ID as the Reference.
type UserRegisteredHandler struct {
	application *application.Application
}

// NewUserRegisteredHandler creates the UserRegisteredV1 Message Handler.
func NewUserRegisteredHandler(
	application *application.Application,
) *UserRegisteredHandler {
	return &UserRegisteredHandler{application: application}
}

// Handle requests the notification, wrapping message.ErrPermanent around an
// invalid payload or recipient so the consumer drops it instead of retrying.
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
