package eventhandler_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/event/outbox/outboxtest"
	"github.com/go-jimu/components/retry"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/components/transaction/transactiontest"
	"github.com/go-jimu/template/internal/business/user/application/eventhandler"
	"github.com/go-jimu/template/internal/business/user/domain"
)

// counterSpy stands for the read model table: a count takes effect when the
// transaction it ran in commits.
type counterSpy struct {
	mu   sync.Mutex
	days []time.Time
	err  error
}

func (c *counterSpy) Add(ctx context.Context, day time.Time) error {
	if c.err != nil {
		return c.err
	}
	return transaction.AfterCommit(ctx, func(context.Context) {
		c.mu.Lock()
		c.days = append(c.days, day)
		c.mu.Unlock()
	})
}

func (c *counterSpy) counted() []time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.days)
}

func newManager(t *testing.T) *transaction.Manager {
	t.Helper()
	manager, err := transaction.NewManager(&transactiontest.Driver{})
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

// Intent: the Relay runs the handler on a committed registration, which is
// counted once on its UTC day, and the record is done in the same
// transaction as the count.
func TestRegistrationCountHandlerCountsOnTheUTCDay(t *testing.T) {
	manager := newManager(t)
	store := &outboxtest.Store{Manager: manager}
	relay, err := outbox.New(store, outbox.NewRegistry(),
		outbox.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
		outbox.WithBackoff(retry.Constant(retry.ConstantConfig{Delay: time.Millisecond, Jitter: retry.JitterNone})),
		outbox.WithPollInterval(5*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	counter := new(counterSpy)
	handler := eventhandler.NewRegistrationCountHandler(manager, counter)
	if err = outbox.Bind(relay, handler.Name(), handler.Handle); err != nil {
		t.Fatal(err)
	}
	go func() { _ = relay.Run(context.Background()) }()
	t.Cleanup(func() { _ = relay.Shutdown(context.Background()) })

	// 23:30 in UTC-8 is the next day in UTC.
	occurredAt := time.Date(2026, 7, 10, 23, 30, 0, 0, time.FixedZone("UTC-8", -8*60*60))
	err = manager.Within(context.Background(), func(ctx context.Context) error {
		return relay.Dispatch(ctx, domain.UserCreated{UserID: "user-1", OccurredAt: occurredAt})
	})
	if err != nil {
		t.Fatal(err)
	}

	want := time.Date(2026, 7, 11, 0, 0, 0, 0, time.UTC)
	deadline := time.Now().Add(5 * time.Second)
	for len(counter.counted()) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := counter.counted(); len(got) != 1 || !got[0].Equal(want) {
		t.Fatalf("counted %v, want once on %v", got, want)
	}
}

// Intent: an event without its creation time cannot be counted on any day,
// so it fails its record instead of retrying forever.
func TestRegistrationCountHandlerRejectsEventsWithoutATime(t *testing.T) {
	counter := new(counterSpy)
	handler := eventhandler.NewRegistrationCountHandler(newManager(t), counter)

	err := handler.Handle(context.Background(), domain.UserCreated{UserID: "user-1"})
	if !errors.Is(err, outbox.ErrPermanent) {
		t.Fatalf("Handle() error = %v, want %v", err, outbox.ErrPermanent)
	}
	if len(counter.counted()) != 0 {
		t.Fatalf("counted %v, want nothing", counter.counted())
	}
}

// Intent: a failed count is returned for the Relay to retry; its transaction
// rolls back, so the event is not marked done.
func TestRegistrationCountHandlerReturnsCountFailure(t *testing.T) {
	countErr := errors.New("lock wait timeout")
	handler := eventhandler.NewRegistrationCountHandler(newManager(t), &counterSpy{err: countErr})

	err := handler.Handle(context.Background(), domain.UserCreated{UserID: "user-1", OccurredAt: time.Now()})
	if !errors.Is(err, countErr) || errors.Is(err, outbox.ErrPermanent) {
		t.Fatalf("Handle() error = %v, want the retryable %v", err, countErr)
	}
}

// Intent: the registration day is the UTC calendar date, at midnight.
func TestRegistrationDay(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 30, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	if got, want := eventhandler.RegistrationDay(at), time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("RegistrationDay(%v) = %v, want %v", at, got, want)
	}
}
