// Package publication translates User Domain Events into the Integration
// Messages the User context publishes. Each translation is a plain function
// of the event, which the User module binds to the Outbox with publish.Bind:
// the Relay runs it on the stored event until the message is published, under
// the event's Delivery key as the message ID.
//
// A translation runs again on every retry, and on records written by an older
// version, so it reads only the event: never the clock, and every field an
// older event may lack is treated as its zero value. Which fields leave the
// context is the published contract's decision, in proto/user/integration.
package publication

import (
	"github.com/go-jimu/components/event/outbox/publish"
	userintegrationv1 "github.com/go-jimu/template/gen/user/integration/v1"
	"github.com/go-jimu/template/internal/business/user/domain"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// UserRegisteredHandler names the must-run handler that publishes
// UserRegisteredV1. It keys the handler's outbox records, so it stays the same
// across versions.
const UserRegisteredHandler = "user.publish-user-registered"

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
