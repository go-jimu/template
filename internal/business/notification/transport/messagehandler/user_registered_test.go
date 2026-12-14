package messagehandler_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/components/message"
	userintegrationv1 "github.com/go-jimu/template/gen/user/integration/v1"
	"github.com/go-jimu/template/internal/business/notification/transport/messagehandler"
	"github.com/samber/oops"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// A valid message requests one notification under its message ID, however
// often it is delivered.
func TestUserRegisteredHandlerRequestsOneWelcomePerMessage(t *testing.T) {
	payload := &userintegrationv1.UserRegisteredV1{
		UserId:     "user-1",
		Name:       "Alice",
		Email:      "alice@example.com",
		OccurredAt: timestamppb.Now(),
	}
	integrationMessage, err := message.New(message.KindOf(payload), payload)
	if err != nil {
		t.Fatal(err)
	}
	app, repository := newApplication(t)
	handler := messagehandler.NewUserRegisteredHandler(app)
	for range 2 {
		if err = handler.Handle(context.Background(), integrationMessage, payload); err != nil {
			t.Fatal(err)
		}
	}
	if len(repository.saved) != 1 || repository.saved[0].Reference != integrationMessage.ID() ||
		repository.saved[0].Recipient.Address != "alice@example.com" {
		t.Fatalf("saved = %#v, want one notification referencing %s", repository.saved, integrationMessage.ID())
	}
}

func TestUserRegisteredHandlerRejectsIncompleteContract(t *testing.T) {
	payload := &userintegrationv1.UserRegisteredV1{UserId: "user-1"}
	integrationMessage, err := message.New(message.KindOf(payload), payload)
	if err != nil {
		t.Fatal(err)
	}
	app, _ := newApplication(t)
	handler := messagehandler.NewUserRegisteredHandler(app)
	var logs bytes.Buffer
	ctx := logging.NewContext(
		context.Background(),
		slog.New(slog.NewJSONHandler(&logs, nil)),
	)
	if err = handler.Handle(ctx, integrationMessage, payload); err == nil {
		t.Fatal("Handle() error = nil, want invalid payload error")
	}
	if !errors.Is(err, message.ErrPermanent) {
		t.Fatalf("Handle() error = %v, want it to match message.ErrPermanent", err)
	}
	enhanced, ok := oops.AsOops(err)
	if !ok || enhanced.Context()["message_id"] != integrationMessage.ID() {
		t.Fatalf("error context = %#v, want message_id %q", enhanced.Context(), integrationMessage.ID())
	}
	if logs.Len() != 0 {
		t.Fatalf("message handler logged an inner error: %q", logs.String())
	}
}

// Notification ignores upstream fields it does not consume (tolerant reader).
func TestUserRegisteredHandlerIgnoresUnusedUpstreamFields(t *testing.T) {
	payload := &userintegrationv1.UserRegisteredV1{
		Name:  "Alice",
		Email: "alice@example.com",
	}
	integrationMessage, err := message.New(message.KindOf(payload), payload)
	if err != nil {
		t.Fatal(err)
	}
	app, repository := newApplication(t)
	handler := messagehandler.NewUserRegisteredHandler(app)
	if err = handler.Handle(context.Background(), integrationMessage, payload); err != nil {
		t.Fatalf("Handle() error = %v, want nil when unused fields are absent", err)
	}
	if len(repository.saved) != 1 || repository.saved[0].Recipient.Address != "alice@example.com" {
		t.Fatalf("saved = %#v, want one notification for alice@example.com", repository.saved)
	}
}

// Every recipient-contract violation matches message.ErrPermanent.
func TestUserRegisteredHandlerMarksContractViolationsPermanent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload *userintegrationv1.UserRegisteredV1
	}{
		{"missing name", &userintegrationv1.UserRegisteredV1{Email: "alice@example.com"}},
		{"missing email", &userintegrationv1.UserRegisteredV1{Name: "Alice"}},
		{"invalid email", &userintegrationv1.UserRegisteredV1{Name: "Alice", Email: "not-an-email"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			integrationMessage, err := message.New(message.KindOf(tc.payload), tc.payload)
			if err != nil {
				t.Fatal(err)
			}
			app, _ := newApplication(t)
			handler := messagehandler.NewUserRegisteredHandler(app)

			err = handler.Handle(context.Background(), integrationMessage, tc.payload)
			if !errors.Is(err, message.ErrPermanent) {
				t.Fatalf("Handle() error = %v, want it to match message.ErrPermanent", err)
			}
		})
	}
}
