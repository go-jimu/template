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
	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/go-jimu/template/internal/business/notification/transport/messagehandler"
	"github.com/samber/oops"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Intent: a valid message requests one Welcome Notification under its
// message ID, and its redelivery requests none more.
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

// Intent: a recipient Notification rejects fails on every redelivery, so the
// consumer drops it instead of retrying.
func TestUserRegisteredHandlerMarksRejectedRecipientsPermanent(t *testing.T) {
	payload := &userintegrationv1.UserRegisteredV1{
		UserId:     "user-1",
		Name:       "Alice",
		Email:      "not-an-address",
		OccurredAt: timestamppb.Now(),
	}
	integrationMessage, err := message.New(message.KindOf(payload), payload)
	if err != nil {
		t.Fatal(err)
	}
	app, _ := newApplication(t)
	err = messagehandler.NewUserRegisteredHandler(app).Handle(context.Background(), integrationMessage, payload)
	if !errors.Is(err, message.ErrPermanent) || !errors.Is(err, domain.ErrInvalidNotification) {
		t.Fatalf("Handle() error = %v, want message.ErrPermanent and domain.ErrInvalidNotification", err)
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

// Intent: every way a payload breaks the published contract fails the same on
// redelivery, so the error matches message.ErrPermanent and the consumer does
// not retry it.
func TestUserRegisteredHandlerMarksContractViolationsPermanent(t *testing.T) {
	valid := func() *userintegrationv1.UserRegisteredV1 {
		return &userintegrationv1.UserRegisteredV1{
			UserId:     "user-1",
			Name:       "Alice",
			Email:      "alice@example.com",
			OccurredAt: timestamppb.Now(),
		}
	}
	missingOccurredAt := valid()
	missingOccurredAt.OccurredAt = nil
	invalidOccurredAt := valid()
	invalidOccurredAt.OccurredAt = &timestamppb.Timestamp{Nanos: -1}

	for _, tc := range []struct {
		name    string
		payload *userintegrationv1.UserRegisteredV1
	}{
		{"missing occurrence time", missingOccurredAt},
		{"invalid occurrence time", invalidOccurredAt},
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
