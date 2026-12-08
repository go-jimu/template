package publication_test

import (
	"testing"
	"time"

	userintegrationv1 "github.com/go-jimu/template/gen/user/integration/v1"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/go-jimu/template/internal/business/user/infrastructure/publication"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Intent: UserRegistered carries the registration into the published
// contract, keyed by the User, at the time the User was created rather than
// the time of a publish attempt.
func TestUserRegisteredTranslatesUserCreated(t *testing.T) {
	occurredAt := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)
	created := domain.UserCreated{
		UserID: "user-1", Name: "Alice", Email: "alice@example.com", OccurredAt: occurredAt,
	}

	out := publication.UserRegistered(created)

	want := &userintegrationv1.UserRegisteredV1{
		UserId: "user-1", Name: "Alice", Email: "alice@example.com", OccurredAt: timestamppb.New(occurredAt),
	}
	if !proto.Equal(out.Payload, want) {
		t.Fatalf("payload = %v, want %v", out.Payload, want)
	}
	if out.Key != "user-1" || !out.OccurredAt.Equal(occurredAt) {
		t.Fatalf("key/occurred at = %q/%v, want user-1/%v", out.Key, out.OccurredAt, occurredAt)
	}
	if out.Kind != "" {
		t.Fatalf("kind = %q, want empty: publish.Bind names it after the payload", out.Kind)
	}
	if out.FactID != "user-1" {
		t.Fatalf("fact ID = %q, want the User ID, so a re-dispatched registration publishes one message", out.FactID)
	}
}

// Intent: a retry runs the translation again on the stored event, so it must
// build the same message every time.
func TestUserRegisteredIsAFunctionOfTheEvent(t *testing.T) {
	created := domain.UserCreated{UserID: "user-1", Name: "Alice", Email: "alice@example.com", OccurredAt: time.Now()}
	first, second := publication.UserRegistered(created), publication.UserRegistered(created)
	if !proto.Equal(first.Payload, second.Payload) || first.Key != second.Key || !first.OccurredAt.Equal(second.OccurredAt) {
		t.Fatalf("translations differ: %+v and %+v", first, second)
	}
}

// Intent: PasswordChanged reaches the published contract as the fact alone,
// keyed by the User, at the time of the change.
func TestPasswordChangedTranslatesPasswordChanged(t *testing.T) {
	occurredAt := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)

	out := publication.PasswordChanged(domain.PasswordChanged{UserID: "user-1", OccurredAt: occurredAt})

	want := &userintegrationv1.PasswordChangedV1{UserId: "user-1", OccurredAt: timestamppb.New(occurredAt)}
	if !proto.Equal(out.Payload, want) {
		t.Fatalf("payload = %v, want %v", out.Payload, want)
	}
	if out.Key != "user-1" || !out.OccurredAt.Equal(occurredAt) {
		t.Fatalf("key/occurred at = %q/%v, want user-1/%v", out.Key, out.OccurredAt, occurredAt)
	}
}
