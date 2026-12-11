//go:build integration

package infrastructure

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/observe"
	jimupgx "github.com/go-jimu/contrib/transaction/pgx"
	"github.com/go-jimu/template/internal/business/notification/application"
	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/go-jimu/template/internal/pkg/runtime/database"
	"github.com/go-jimu/template/internal/pkg/runtime/database/postgrestest"
	"github.com/go-jimu/template/internal/pkg/runtime/messagebus"
)

type recordingDispatcher struct{ events []event.Event }

func (d *recordingDispatcher) Dispatch(ctx context.Context, e event.Event) error {
	return d.DispatchAll(ctx, []event.Event{e})
}

func (d *recordingDispatcher) DispatchAll(_ context.Context, events []event.Event) error {
	d.events = append(d.events, events...)
	return nil
}

func (*recordingDispatcher) Close(context.Context) error { return nil }

// On PostgreSQL, a redelivered message requests one notification, delivery records
// it as sent, and a stale save is refused.
func TestPostgreSQLWelcomeNotification(t *testing.T) {
	pool := postgrestest.NewPool(t)
	db, err := jimupgx.New(pool)
	if err != nil {
		t.Fatal(err)
	}
	transactor := database.NewTransactor(db)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	messages, err := messagebus.NewInbox(messagebus.InboxConfig{Retention: "168h", PurgeInterval: "1h"},
		db, transactor, logger, observe.NopObserver())
	if err != nil {
		t.Fatal(err)
	}
	repository := NewNotificationRepository(db)
	dispatcher := &recordingDispatcher{}
	app := application.NewApplication(transactor, repository, dispatcher, messages, NewLogDelivery())
	ctx := context.Background()

	request := application.RequestWelcomeNotification{
		Recipient: application.Recipient{Address: "alice@example.com", DisplayName: "Alice"},
		Reference: "user.integration.v1.UserRegisteredV1/0193b1c4",
	}
	for range 2 {
		if err = app.RequestWelcomeNotification(ctx, request); err != nil {
			t.Fatal(err)
		}
	}
	var notifications, inboxRecords int
	if err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM welcome_notification").Scan(&notifications); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM inbox_records WHERE message_id = $1", request.Reference).Scan(&inboxRecords); err != nil {
		t.Fatal(err)
	}
	if notifications != 1 || inboxRecords != 1 || len(dispatcher.events) != 1 {
		t.Fatalf("notifications/inbox records/events = %d/%d/%d, want one each", notifications, inboxRecords, len(dispatcher.events))
	}

	id := dispatcher.events[0].(domain.WelcomeNotificationRequested).NotificationID
	stale, err := repository.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if stale.Sent() || stale.Version != 1 || stale.Recipient.Address != "alice@example.com" || stale.Reference != request.Reference {
		t.Fatalf("loaded = %#v, want the pending request", stale)
	}
	if err = app.SendWelcomeNotification(ctx, application.SendWelcomeNotification{NotificationID: id}); err != nil {
		t.Fatal(err)
	}
	sent, err := repository.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !sent.Sent() || sent.Version != 2 {
		t.Fatalf("after delivery: sent %v at version %d, want sent at 2", sent.Sent(), sent.Version)
	}
	if err = stale.MarkSent(); err != nil {
		t.Fatal(err)
	}
	if err = repository.Save(ctx, stale); !errors.Is(err, domain.ErrConcurrentModification) {
		t.Fatalf("stale Save() = %v, want %v", err, domain.ErrConcurrentModification)
	}
	if _, err = repository.Get(ctx, "0197e113-98c8-7c96-a6cd-1d1fc868825a"); !errors.Is(err, domain.ErrNotificationNotFound) {
		t.Fatalf("Get(missing) = %v, want %v", err, domain.ErrNotificationNotFound)
	}
}
