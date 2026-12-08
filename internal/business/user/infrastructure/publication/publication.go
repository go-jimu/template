// Package publication is the User context's outbound Integration Message
// adapter: Bind lists the messages the context publishes, and each
// translation turns a Domain Event into one of them.
//
// Bind binds each translation to the Outbox with publish.Bind, as a must-run
// handler. The Relay runs it on the stored event and publishes the message
// through message.Publisher until Publish succeeds, under a message ID the
// consumer's Inbox deduplicates by. A translation sets FactID when the event
// carries the identity of its fact, so the Inbox also drops the fact
// dispatched again; see "Message ID" in package publish.
//
// A translation runs again on every retry, and on records written by an older
// version, so it is a function of the event alone: it reads no clock, and a
// field an older event lacks reads as its zero value. Which fields leave the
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

// PasswordChangedHandler is the stable name of the must-run handler that
// publishes PasswordChangedV1; it keys the handler's outbox records.
const PasswordChangedHandler = "user.publish-password-changed"

// UserRegisteredHandler is the stable name of the must-run handler that
// publishes UserRegisteredV1; it keys the handler's outbox records.
const UserRegisteredHandler = "user.publish-user-registered"

// Bind binds every Integration Message the User context publishes, one line
// each, to the Relay, which publishes them through publisher.
func Bind(relay *outbox.Outbox, publisher message.Publisher) error {
	return errors.Join(
		publish.Bind(relay, UserRegisteredHandler, publisher, UserRegistered),
		publish.Bind(relay, PasswordChangedHandler, publisher, PasswordChanged),
	)
}

// UserRegistered translates UserCreated into UserRegisteredV1, keyed by the
// User so one User's messages keep their order. A User registers once, so
// its ID identifies the fact.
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

// PasswordChanged translates PasswordChanged into PasswordChangedV1, keyed by
// the User so one User's messages keep their order. A User changes its
// password many times and the event carries no version, so it sets no FactID.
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
