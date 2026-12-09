//go:build integration

package infrastructure

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/message"
	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	userintegrationv1 "github.com/go-jimu/template/gen/user/integration/v1"
	"github.com/go-jimu/template/internal/business/user/application"
	"github.com/go-jimu/template/internal/business/user/application/eventhandler"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/go-jimu/template/internal/business/user/infrastructure/publication"
	"github.com/go-jimu/template/internal/pkg/database"
	"github.com/go-jimu/template/internal/pkg/eventbus"
	"github.com/go-jimu/template/internal/pkg/idempotency"
	"github.com/go-jimu/template/internal/pkg/telemetry"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"xorm.io/xorm"
)

// publishedMessage is a message and the span context it was published under.
type publishedMessage struct {
	message message.Message
	span    trace.SpanContext
}

type publishedMessages chan publishedMessage

func (p publishedMessages) Publish(ctx context.Context, m message.Message) error {
	p <- publishedMessage{message: m, span: trace.SpanContextFromContext(ctx)}
	return nil
}

// Intent: registration commits the User, its outbox records, and its request's
// replay snapshot together, and a retry of the request replays it; the Relay
// publishes UserRegisteredV1 under a stable message ID; and a rolled back
// registration transaction leaves neither User nor outbox record. The handler runs under a span of
// its own on the registration's trace.
func TestMySQLRegistrationThroughOutbox(t *testing.T) {
	engine := newMySQLEngine(t)
	db, err := jimuxorm.New(engine)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	config := eventbus.Config{
		BufferSize: 1, Workers: 1, HandlerTimeout: "1s",
		Outbox: eventbus.OutboxConfig{
			Owner: "integration", Lease: "30s", PollInterval: "100ms", Workers: 1, BatchSize: 8,
			MinBackoff: "100ms", MaxBackoff: "1s", Retention: "24h",
		},
	}
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	observer := telemetry.NewObserver(provider)
	bestEffort, _, err := eventbus.NewBestEffort(config, logger, observer)
	if err != nil {
		t.Fatal(err)
	}
	if err = bestEffort.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	relay, dispatcher, err := eventbus.NewOutbox(config, db, outbox.NewRegistry(), bestEffort, logger, observer)
	if err != nil {
		t.Fatal(err)
	}
	published := make(publishedMessages, 1)
	if err = publication.Bind(relay, published); err != nil {
		t.Fatal(err)
	}
	transactor := database.NewTransactor(db)
	counts := eventhandler.NewRegistrationCountHandler(transactor, NewRegistrationCounter(db))
	if err = outbox.Bind(relay, counts.Name(), counts.Handle); err != nil {
		t.Fatal(err)
	}
	repository := NewUserRepository(db)
	guard, err := idempotency.NewGuard(idempotency.Config{
		Owner: "integration", Lease: "30s", Retention: "24h", PurgeInterval: "1h",
	}, db, transactor, logger, observer)
	if err != nil {
		t.Fatal(err)
	}
	app := application.NewApplication(transactor, repository, dispatcher, guard)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = relay.Run(ctx) }()
	t.Cleanup(func() {
		closeCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_ = relay.Shutdown(closeCtx)
		_ = bestEffort.Shutdown(closeCtx)
	})

	// The first registration and the ID its message was published under.
	var registered domain.UserCreated
	var registeredID string

	t.Run("committed registration is published once", func(t *testing.T) {
		requestCtx, request := provider.Tracer("test").Start(ctx, "request")
		command := application.CreateUser{
			RequestID: "registration-outbox", Name: "Outbox", Password: "current-pass", Email: "outbox@example.com",
		}
		created, err := app.CreateUser(requestCtx, command)
		if err != nil {
			t.Fatal(err)
		}
		// A retry, as after a lost reply, replays the registration: the
		// count and record checks below see one registration.
		retried, err := app.CreateUser(requestCtx, command)
		if err != nil {
			t.Fatal(err)
		}
		if retried.ID != created.ID {
			t.Fatalf("retried User %q, want the first %q", retried.ID, created.ID)
		}
		var completed int
		if _, err = engine.SQL("SELECT COUNT(*) FROM idempotency_records WHERE scope = 'user.create' AND status = 2").Get(&completed); err != nil {
			t.Fatal(err)
		}
		if completed != 1 {
			t.Fatalf("completed registration requests = %d, want 1", completed)
		}

		request.End()
		var got publishedMessage
		select {
		case got = <-published:
		case <-time.After(10 * time.Second):
			t.Fatal("UserRegisteredV1 was not published")
		}
		sent := got.message
		var recordID string
		if _, err = engine.SQL("SELECT id FROM outbox_records WHERE handler = ?", publication.UserRegisteredHandler).Get(&recordID); err != nil {
			t.Fatal(err)
		}
		if sent.ID() == "" || sent.ID() == recordID+"/0" || sent.Key() != created.ID {
			t.Fatalf("message ID/key = %q/%q, want an ID derived from the fact, not the record, and key %q", sent.ID(), sent.Key(), created.ID)
		}
		registered = domain.UserCreated{UserID: created.ID, Name: "Outbox", Email: "outbox@example.com", OccurredAt: sent.OccurredAt()}
		registeredID = sent.ID()
		waitForStatus(t, engine, recordID, outbox.StatusDone)
		if got.span.TraceID() != request.SpanContext().TraceID() {
			t.Fatalf("handler trace = %s, want the registration's %s", got.span.TraceID(), request.SpanContext().TraceID())
		}
		// The registration commits inside the Guard's execution span, so the
		// handler runs under it, on the registration's trace.
		handled := endedSpan(t, recorder, got.span.SpanID())
		executed := endedSpan(t, recorder, handled.Parent().SpanID())
		if handled.Name() != "event.outbox.handle" || executed.Name() != "idempotency.execute" ||
			executed.Parent().SpanID() != request.SpanContext().SpanID() {
			t.Fatalf("handler span %q under %q under %s, want event.outbox.handle under the Guard's span under the registration span %s",
				handled.Name(), executed.Name(), executed.Parent().SpanID(), request.SpanContext().SpanID())
		}
		select {
		case again := <-published:
			t.Fatalf("published again: %q", again.message.ID())
		default:
		}

		// The count handler's record is done in the transaction that
		// counted the registration, once.
		var countRecordID string
		if _, err = engine.SQL("SELECT id FROM outbox_records WHERE handler = ?", counts.Name()).Get(&countRecordID); err != nil {
			t.Fatal(err)
		}
		waitForStatus(t, engine, countRecordID, outbox.StatusDone)
		var registrations int64
		if _, err = engine.SQL("SELECT COALESCE(SUM(registrations), 0) FROM user_registration_daily").Get(&registrations); err != nil {
			t.Fatal(err)
		}
		if registrations != 1 {
			t.Fatalf("registrations counted = %d, want 1", registrations)
		}
	})

	t.Run("rolled back registration leaves no User and no record", func(t *testing.T) {
		user, err := domain.NewUser("Rollback", "current-pass", "rollback@example.com")
		if err != nil {
			t.Fatal(err)
		}
		abort := errors.New("abort registration")
		err = transactor.Within(ctx, func(ctx context.Context) error {
			if err := repository.Save(ctx, user); err != nil {
				return err
			}
			if err := dispatcher.DispatchAll(ctx, user.Events.Drain()); err != nil {
				return err
			}
			return abort
		})
		if !errors.Is(err, abort) {
			t.Fatalf("Within() error = %v, want %v", err, abort)
		}
		if _, err = repository.Get(ctx, user.ID); !errors.Is(err, domain.ErrUserNotFound) {
			t.Fatalf("Get() error = %v, want %v", err, domain.ErrUserNotFound)
		}
		var records int
		if _, err = engine.SQL("SELECT COUNT(*) FROM outbox_records").Get(&records); err != nil {
			t.Fatal(err)
		}
		// One record per must-run handler, publication and count.
		if records != 2 {
			t.Fatalf("outbox records = %d, want only the committed registration's 2", records)
		}
	})

	t.Run("committed password change is published", func(t *testing.T) {
		created, err := app.CreateUser(ctx, application.CreateUser{
			RequestID: "registration-changer", Name: "Changer", Password: "current-pass", Email: "changer@example.com",
		})
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-published: // UserRegisteredV1 of the new User
		case <-time.After(10 * time.Second):
			t.Fatal("UserRegisteredV1 was not published")
		}
		if err = app.ChangePassword(ctx, application.ChangePassword{
			UserID: created.ID, CurrentPassword: "current-pass", NewPassword: "next-pass-1",
		}); err != nil {
			t.Fatal(err)
		}
		var got publishedMessage
		select {
		case got = <-published:
		case <-time.After(10 * time.Second):
			t.Fatal("PasswordChangedV1 was not published")
		}
		payload, ok := got.message.Payload().(*userintegrationv1.PasswordChangedV1)
		if !ok || payload.GetUserId() != created.ID || got.message.Key() != created.ID {
			t.Fatalf("published %T %v with key %q, want PasswordChangedV1 of %s", got.message.Payload(), got.message.Payload(), got.message.Key(), created.ID)
		}
	})

	// Last: the extra records would change the counts above.
	t.Run("a registration dispatched again is published under the same message ID", func(t *testing.T) {
		if registeredID == "" {
			t.Skip("the first registration was not published")
		}
		if err := transactor.Within(ctx, func(ctx context.Context) error {
			return dispatcher.Dispatch(ctx, registered)
		}); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-published:
			if got.message.ID() != registeredID {
				t.Fatalf("message ID = %q, want %q of the first dispatch, which the consumer's Inbox drops", got.message.ID(), registeredID)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("UserRegisteredV1 was not published again")
		}
	})
}

func waitForStatus(t *testing.T, engine *xorm.Engine, recordID string, want outbox.Status) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var status int
		if _, err := engine.SQL("SELECT status FROM outbox_records WHERE id = ?", recordID).Get(&status); err != nil {
			t.Fatal(err)
		}
		if outbox.Status(status) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("record status = %d, want %d", status, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// endedSpan waits for the span with id to end: the Relay ends a handler's
// span after Handle returns.
func endedSpan(t *testing.T, recorder *tracetest.SpanRecorder, id trace.SpanID) sdktrace.ReadOnlySpan {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, span := range recorder.Ended() {
			if span.SpanContext().SpanID() == id {
				return span
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("span %s did not end", id)
	return nil
}
