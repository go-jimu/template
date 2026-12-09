// Package publication translates the User context's Domain Events into its
// Integration Messages. Bind binds each translation to the Outbox as a
// must-run Event Handler, which publishes until Publish succeeds under a
// message ID the consumer's Inbox deduplicates by.
//
// A translation runs again on every retry and on records an older version
// wrote, so it reads the event alone: no clock, and a missing field reads as
// its zero value. It sets FactID when the event identifies its fact, so the
// Inbox also drops the fact dispatched twice; see "Message ID" in package
// publish.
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

// PasswordChangedHandler keys the outbox records of the must-run Event Handler
// that publishes PasswordChangedV1.
const PasswordChangedHandler = "user.publish-password-changed"

// UserRegisteredHandler keys the outbox records of the must-run Event Handler
// that publishes UserRegisteredV1.
const UserRegisteredHandler = "user.publish-user-registered"

// Bind binds every Integration Message the User context publishes to the Relay, which publishes through publisher.
func Bind(relay *outbox.Outbox, publisher message.Publisher) error {
	return errors.Join(
		publish.Bind(relay, UserRegisteredHandler, publisher, UserRegistered),
		publish.Bind(relay, PasswordChangedHandler, publisher, PasswordChanged),
	)
}

// UserRegistered translates UserCreated into UserRegisteredV1, keyed by the User and identified by its ID, since a User registers once.
func UserRegistered(created domain.UserCreated) publish.Outgoing {
	return publish.Outgoing{
		FactID: created.UserID,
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

// PasswordChanged translates PasswordChanged into PasswordChangedV1, keyed by the User and without a FactID, since a User changes its password many times.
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
