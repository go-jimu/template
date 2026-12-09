package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/message/inbox/inboxtest"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/components/transaction/transactiontest"
	"github.com/go-jimu/template/internal/business/notification/application"
	"github.com/go-jimu/template/internal/business/notification/domain"
)

type repositoryFake struct {
	stored  map[string]domain.WelcomeNotification
	saves   int
	saveErr error
}

func (r *repositoryFake) Get(_ context.Context, id string) (*domain.WelcomeNotification, error) {
	stored, ok := r.stored[id]
	if !ok {
		return nil, domain.ErrNotificationNotFound
	}
	return &stored, nil
}

func (r *repositoryFake) Save(_ context.Context, notification *domain.WelcomeNotification) error {
	r.saves++
	if r.saveErr != nil {
		return r.saveErr
	}
	if r.stored == nil {
		r.stored = map[string]domain.WelcomeNotification{}
	}
	r.stored[notification.ID] = *notification
	return nil
}

type dispatcherFake struct{ events []event.Event }

func (d *dispatcherFake) Dispatch(ctx context.Context, e event.Event) error {
	return d.DispatchAll(ctx, []event.Event{e})
}

func (d *dispatcherFake) DispatchAll(_ context.Context, events []event.Event) error {
	d.events = append(d.events, events...)
	return nil
}

func (*dispatcherFake) Close(context.Context) error { return nil }

type deliveryFake struct {
	delivered []application.Welcome
	err       error
}

func (d *deliveryFake) DeliverWelcome(_ context.Context, welcome application.Welcome) error {
	d.delivered = append(d.delivered, welcome)
	return d.err
}

type harness struct {
	app        *application.Application
	driver     *transactiontest.Driver
	repository *repositoryFake
	dispatcher *dispatcherFake
	delivery   *deliveryFake
}

func newHarness(t *testing.T) harness {
	t.Helper()
	driver := new(transactiontest.Driver)
	manager, err := transaction.NewManager(driver)
	if err != nil {
		t.Fatal(err)
	}
	messages, err := inbox.New(&inboxtest.Store{Manager: manager}, manager)
	if err != nil {
		t.Fatal(err)
	}
	h := harness{
		driver: driver, repository: &repositoryFake{}, dispatcher: &dispatcherFake{}, delivery: &deliveryFake{},
	}
	h.app = application.NewApplication(manager, h.repository, h.dispatcher, messages, h.delivery)
	return h
}

var welcomeAlice = application.RequestWelcomeNotification{
	Recipient: application.Recipient{Address: "alice@example.com", DisplayName: "Alice"},
	Reference: "message-1",
}

// Intent: a request commits the message record, the notification, and its
// event together, and a redelivered message requests nothing more.
func TestRequestWelcomeNotificationOncePerMessage(t *testing.T) {
	h := newHarness(t)
	for range 2 {
		if err := h.app.RequestWelcomeNotification(context.Background(), welcomeAlice); err != nil {
			t.Fatal(err)
		}
	}
	if h.repository.saves != 1 || len(h.dispatcher.events) != 1 {
		t.Fatalf("saves/events = %d/%d, want one request", h.repository.saves, len(h.dispatcher.events))
	}
	for _, tx := range h.driver.Transactions() {
		if tx.State() != transactiontest.Committed {
			t.Fatalf("transaction %s, want committed", tx.State())
		}
	}
}

// Intent: a request that fails leaves its message unrecorded, so the
// redelivery requests the notification.
func TestRequestWelcomeNotificationRetriesAFailedRequest(t *testing.T) {
	h := newHarness(t)
	h.repository.saveErr = errors.New("database unavailable")
	if err := h.app.RequestWelcomeNotification(context.Background(), welcomeAlice); err == nil {
		t.Fatal("RequestWelcomeNotification() = nil, want the save error")
	}
	h.repository.saveErr = nil
	if err := h.app.RequestWelcomeNotification(context.Background(), welcomeAlice); err != nil {
		t.Fatal(err)
	}
	if len(h.repository.stored) != 1 || len(h.dispatcher.events) != 1 {
		t.Fatalf("stored/events = %d/%d, want the redelivery requested", len(h.repository.stored), len(h.dispatcher.events))
	}
}

func TestRequestWelcomeNotificationRejectsInvalidRecipients(t *testing.T) {
	h := newHarness(t)
	invalid := welcomeAlice
	invalid.Recipient.Address = "not-an-address"
	if err := h.app.RequestWelcomeNotification(context.Background(), invalid); !errors.Is(err, domain.ErrInvalidNotification) {
		t.Fatalf("error = %v, want %v", err, domain.ErrInvalidNotification)
	}
}

func requestedID(t *testing.T, h harness) string {
	t.Helper()
	if err := h.app.RequestWelcomeNotification(context.Background(), welcomeAlice); err != nil {
		t.Fatal(err)
	}
	return h.dispatcher.events[0].(domain.WelcomeNotificationRequested).NotificationID
}

// Intent: a delivery reaches the Recipient under the notification's ID and
// is recorded; a repeated task delivers nothing more.
func TestSendWelcomeNotificationDeliversOnce(t *testing.T) {
	h := newHarness(t)
	id := requestedID(t, h)
	for range 2 {
		if err := h.app.SendWelcomeNotification(context.Background(), application.SendWelcomeNotification{NotificationID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if len(h.delivery.delivered) != 1 || h.delivery.delivered[0].NotificationID != id ||
		h.delivery.delivered[0].Recipient.Address != "alice@example.com" {
		t.Fatalf("delivered = %#v, want one delivery of %s", h.delivery.delivered, id)
	}
	if stored := h.repository.stored[id]; !stored.Sent() {
		t.Fatal("notification not recorded as sent")
	}
}

// Intent: a failed delivery stays pending, so the task's retry delivers it.
func TestSendWelcomeNotificationLeavesAFailedDeliveryPending(t *testing.T) {
	h := newHarness(t)
	id := requestedID(t, h)
	unavailable := errors.New("provider unavailable")
	h.delivery.err = unavailable
	err := h.app.SendWelcomeNotification(context.Background(), application.SendWelcomeNotification{NotificationID: id})
	if !errors.Is(err, unavailable) {
		t.Fatalf("error = %v, want %v", err, unavailable)
	}
	if stored := h.repository.stored[id]; stored.Sent() {
		t.Fatal("a failed delivery was recorded as sent")
	}
}

func TestSendWelcomeNotificationReportsUnknownNotifications(t *testing.T) {
	h := newHarness(t)
	err := h.app.SendWelcomeNotification(context.Background(), application.SendWelcomeNotification{NotificationID: "missing"})
	if !errors.Is(err, domain.ErrNotificationNotFound) {
		t.Fatalf("error = %v, want %v", err, domain.ErrNotificationNotFound)
	}
}
