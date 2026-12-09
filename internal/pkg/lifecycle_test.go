package pkg_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/event/inmem"
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/event/outbox/outboxtest"
	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/idempotency/idempotencytest"
	"github.com/go-jimu/components/lifecycle"
	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/message/inbox/inboxtest"
	"github.com/go-jimu/components/transaction"
	"github.com/go-jimu/components/transaction/transactiontest"
	"github.com/go-jimu/template/internal/pkg"
	"github.com/go-jimu/template/internal/pkg/connectrpc"
	"github.com/go-jimu/template/internal/pkg/messagebus"
	"github.com/go-jimu/template/internal/pkg/task"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
)

type probeEvent struct{}

func (probeEvent) Kind() event.Kind { return "probe" }

// entryPoint is a fake entry point: it records its start and shutdown, checks
// that the best-effort dispatcher accepts events on both, and exits on its
// own when told to.
type entryPoint struct {
	name       string
	journal    *journal
	bestEffort *inmem.Dispatcher
	exited     chan struct{}
	exitErr    error
}

func (e *entryPoint) Start(ctx context.Context) error {
	e.journal.add("start " + e.name)
	e.journal.check(e.name+" start", e.bestEffort.Dispatch(ctx, probeEvent{}))
	e.exited = make(chan struct{})
	return nil
}

func (e *entryPoint) Shutdown(ctx context.Context) error {
	e.journal.add("shutdown " + e.name)
	e.journal.check(e.name+" shutdown", e.bestEffort.Dispatch(ctx, probeEvent{}))
	select {
	case <-e.exited:
	default:
		close(e.exited)
	}
	return nil
}

func (e *entryPoint) Exited() <-chan struct{} { return e.exited }
func (e *entryPoint) ExitErr() error          { return e.exitErr }

// exit stops the entry point on its own, as a failed accept loop does.
func (e *entryPoint) exit(err error) {
	e.exitErr = err
	close(e.exited)
}

type journal struct {
	mu      sync.Mutex
	entries []string
	errs    []error
}

func (j *journal) add(entry string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.entries = append(j.entries, entry)
}

func (j *journal) check(at string, err error) {
	if err == nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.errs = append(j.errs, errors.New(at+": "+err.Error()))
}

func (j *journal) snapshot() ([]string, []error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.entries), slices.Clone(j.errs)
}

// newLifecycle builds pkg.Lifecycle over a real best-effort dispatcher,
// Outbox, idempotency Guard, and Inbox, on in-memory stores, and three fake
// entry points.
func newLifecycle(t *testing.T) (*fxtest.App, *entryPoint, *entryPoint, *journal) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	bestEffort := inmem.New(inmem.WithLogger(logger))
	relay, err := outbox.New(new(outboxtest.Store), outbox.NewRegistry(),
		outbox.WithLogger(logger), outbox.WithBestEffort(bestEffort))
	if err != nil {
		t.Fatal(err)
	}
	guard, err := idempotency.New(new(idempotencytest.Store), idempotency.WithLogger(logger))
	if err != nil {
		t.Fatal(err)
	}
	manager, err := transaction.NewManager(new(transactiontest.Driver))
	if err != nil {
		t.Fatal(err)
	}
	messages, err := inbox.New(&inboxtest.Store{Manager: manager}, manager, inbox.WithLogger(logger))
	if err != nil {
		t.Fatal(err)
	}
	record := new(journal)
	consumer := &entryPoint{name: "consumer", journal: record, bestEffort: bestEffort}
	worker := &entryPoint{name: "worker", journal: record, bestEffort: bestEffort}
	server := &entryPoint{name: "server", journal: record, bestEffort: bestEffort}
	app := fxtest.New(t,
		fx.Supply(
			logger,
			bestEffort,
			relay,
			guard,
			messages,
			messagebus.Consuming{Service: consumer},
			task.Working{Service: worker},
			connectrpc.Serving{Service: server},
		),
		pkg.Lifecycle,
	)
	return app, consumer, server, record
}

var _ lifecycle.Exiter = (*entryPoint)(nil)

// Intent: the best-effort dispatcher runs before the entry points start and
// until they have shut down, and the entry points start in order and shut
// down in reverse.
func TestLifecycleOrdersTheRuntimes(t *testing.T) {
	app, _, _, record := newLifecycle(t)
	app.RequireStart()
	app.RequireStop()

	entries, errs := record.snapshot()
	want := []string{
		"start consumer", "start worker", "start server",
		"shutdown server", "shutdown worker", "shutdown consumer",
	}
	if !slices.Equal(entries, want) {
		t.Fatalf("runtime order = %q, want %q", entries, want)
	}
	if len(errs) > 0 {
		t.Fatalf("best-effort dispatcher rejected an entry point's event: %v", errs)
	}
}

// Intent: a runtime that stops serving on its own shuts the process down
// with a failing exit code, and the others still shut down in order.
func TestLifecycleShutsDownWhenARuntimeExits(t *testing.T) {
	app, _, server, record := newLifecycle(t)
	app.RequireStart()

	server.exit(errors.New("accept loop failed"))
	select {
	case signal := <-app.Wait():
		if signal.ExitCode != 1 {
			t.Fatalf("shutdown exit code = %d, want 1", signal.ExitCode)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a runtime exit did not shut the process down")
	}
	app.RequireStop()

	if entries, _ := record.snapshot(); !slices.Contains(entries, "shutdown consumer") {
		t.Fatalf("runtime order = %q, want the consumer shut down", entries)
	}
}
