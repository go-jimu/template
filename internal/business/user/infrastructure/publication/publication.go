// Package publication is the User context's outbound Integration Message
// adapter: Bind lists the messages the context publishes, and each
// translation turns a Domain Event into one of them.
//
// Bind binds each translation to the Outbox with publish.Bind. The Relay
// runs it on the stored event and publishes the message through the
// message.Publisher, the Kafka producer, until Publish succeeds, under the
// event's Delivery key as the message ID; the consumer deduplicates the
// retries by it.
//
// A translation runs again on every retry, and on records written by an older
// version, so it reads only the event: never the clock, and every field an
// older event may lack is treated as its zero value. Which fields leave the
// context is the published contract's decision, in proto/user/integration.
package publication

import (
	"errors"

	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/event/outbox/publish"
	"github.com/go-jimu/components/message"
	userintegrationv1 "github.com/go-jimu/template/gen/user/integration/v1"
	"github.com/go-jimu/template/internal/business/user/domain"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// PasswordChangedHandler names the must-run handler that publishes
// PasswordChangedV1. It keys the handler's outbox records, so it stays the
// same across versions.
const PasswordChangedHandler = "user.publish-password-changed"

// UserRegisteredHandler names the must-run handler that publishes
// UserRegisteredV1. It keys the handler's outbox records, so it stays the same
// across versions.
const UserRegisteredHandler = "user.publish-user-registered"

// Bind registers every Integration Message the User context publishes, one
// line each, on the Outbox's Relay, which publishes them through publisher.
func Bind(relay *outbox.Outbox, publisher message.Publisher) error {
	return errors.Join(
		publish.Bind(relay, UserRegisteredHandler, publisher, UserRegistered),
		publish.Bind(relay, PasswordChangedHandler, publisher, PasswordChanged),
	)
}

// UserRegistered translates UserCreated into UserRegisteredV1, keyed by the
// User so one User's messages keep their order.
func UserRegistered(created domain.UserCreated) publish.Outgoing {
	return publish.Outgoing{
		Payload: &userintegrationv1.UserRegisteredV1{
			UserId:     created.UserID,
			Name:       created.Name,
			Email:      created.Email,
			OccurredAt: timestamppb.New(created.OccurredAt),
		},
		Key:        created.UserID,
		OccurredAt: created.OccurredAt,
	}
}

// PasswordChanged translates PasswordChanged into PasswordChangedV1, keyed by
// the User so one User's messages keep their order.
func PasswordChanged(changed domain.PasswordChanged) publish.Outgoing {
	return publish.Outgoing{
		Payload: &userintegrationv1.PasswordChangedV1{
			UserId:     changed.UserID,
			OccurredAt: timestamppb.New(changed.OccurredAt),
		},
		Key:        changed.UserID,
		OccurredAt: changed.OccurredAt,
	}
}
