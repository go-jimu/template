package jimu_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/go-jimu/components/lifecycle"
	"github.com/go-jimu/template/internal/jimu"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
)

// runtime records its start and shutdown in a shared journal, and exits on its own when told to.
type runtime struct {
	name    string
	journal *journal
	exited  chan struct{}
	exitErr error
}

func (r *runtime) Start(context.Context) error {
	r.journal.add("start " + r.name)
	r.exited = make(chan struct{})
	return nil
}

func (r *runtime) Shutdown(context.Context) error {
	r.journal.add("shutdown " + r.name)
	select {
	case <-r.exited:
	default:
		close(r.exited)
	}
	return nil
}

func (r *runtime) Exited() <-chan struct{} { return r.exited }
func (r *runtime) ExitErr() error          { return r.exitErr }

// exit stops the runtime on its own, as a failed accept loop does.
func (r *runtime) exit(err error) {
	r.exitErr = err
	close(r.exited)
}

var _ lifecycle.Exiter = (*runtime)(nil)

type journal struct {
	mu      sync.Mutex
	entries []string
}

func (j *journal) add(entry string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.entries = append(j.entries, entry)
}

func (j *journal) snapshot() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.entries)
}

// newLifecycle runs jimu.Lifecycle over fake runtimes contributed out of stage order.
func newLifecycle(t *testing.T) (*fxtest.App, map[string]*runtime, *journal) {
	t.Helper()
	record := new(journal)
	stages := map[string]jimu.Stage{
		"server":     jimu.StageServe,
		"worker":     jimu.StageConsume,
		"consumer":   jimu.StageConsume,
		"relay":      jimu.StageRelay,
		"dispatcher": jimu.StageDispatch,
	}
	runtimes := map[string]*runtime{}
	options := []fx.Option{fx.Supply(slog.New(slog.NewTextHandler(io.Discard, nil)))}
	for name, stage := range stages {
		r := &runtime{name: name, journal: record}
		runtimes[name] = r
		options = append(options, jimu.Contribute(func() jimu.Runtime {
			return jimu.Runtime{Name: name, Stage: stage, Service: r}
		}))
	}
	app := fxtest.New(t, append(options, jimu.Lifecycle)...)
	return app, runtimes, record
}

// Runtimes start by stage, then by name, and shut down in reverse.
func TestLifecycleOrdersTheRuntimes(t *testing.T) {
	app, _, record := newLifecycle(t)
	app.RequireStart()
	app.RequireStop()

	want := []string{
		"start dispatcher", "start relay", "start consumer", "start worker", "start server",
		"shutdown server", "shutdown worker", "shutdown consumer", "shutdown relay", "shutdown dispatcher",
	}
	if got := record.snapshot(); !slices.Equal(got, want) {
		t.Fatalf("runtime order = %q, want %q", got, want)
	}
}

// A runtime that stops on its own shuts the process down with a failing exit
// code, the others still in order.
func TestLifecycleShutsDownWhenARuntimeExits(t *testing.T) {
	app, runtimes, record := newLifecycle(t)
	app.RequireStart()

	runtimes["server"].exit(errors.New("accept loop failed"))
	select {
	case signal := <-app.Wait():
		if signal.ExitCode != 1 {
			t.Fatalf("shutdown exit code = %d, want 1", signal.ExitCode)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a runtime exit did not shut the process down")
	}
	app.RequireStop()

	if entries := record.snapshot(); !slices.Contains(entries, "shutdown dispatcher") {
		t.Fatalf("runtime order = %q, want the dispatcher shut down", entries)
	}
}
