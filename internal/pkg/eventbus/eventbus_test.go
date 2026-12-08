package eventbus_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/event/inmem"
	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/components/observe"
	"github.com/go-jimu/template/internal/pkg/eventbus"
	"github.com/go-jimu/template/internal/pkg/telemetry"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
)

type testEvent struct{}

func (testEvent) Kind() event.Kind { return "test.event" }

type testHandler struct {
	handled chan struct{}
}

func (*testHandler) Listening() []event.Kind { return []event.Kind{"test.event"} }

func (h *testHandler) Handle(context.Context, event.Event) {
	h.handled <- struct{}{}
}

func TestDispatcherRejectsEventsAfterFxStop(t *testing.T) {
	var dispatcher *inmem.Dispatcher
	app := fxtest.New(
		t,
		fx.Supply(
			validConfig(),
			slog.New(slog.NewTextHandler(io.Discard, nil)),
		),
		fx.Provide(eventbus.NewBestEffort, observe.NopObserver),
		fx.Invoke(func(lifecycle fx.Lifecycle, dispatcher *inmem.Dispatcher) {
			lifecycle.Append(fx.StartStopHook(dispatcher.Start, dispatcher.Shutdown))
		}),
		fx.Populate(&dispatcher),
	)
	app.RequireStart()
	app.RequireStop()

	if err := dispatcher.Dispatch(context.Background(), testEvent{}); !errors.Is(err, event.ErrDispatcherClosed) {
		t.Fatalf("Dispatch() error = %v, want %v", err, event.ErrDispatcherClosed)
	}
}

func TestDispatcherDrainsAcceptedEventsDuringFxStop(t *testing.T) {
	var dispatcher *inmem.Dispatcher
	var subscriber event.Subscriber
	app := fxtest.New(
		t,
		fx.Supply(
			validConfig(),
			slog.New(slog.NewTextHandler(io.Discard, nil)),
		),
		fx.Provide(eventbus.NewBestEffort, observe.NopObserver),
		fx.Invoke(func(lifecycle fx.Lifecycle, dispatcher *inmem.Dispatcher) {
			lifecycle.Append(fx.StartStopHook(dispatcher.Start, dispatcher.Shutdown))
		}),
		fx.Populate(&dispatcher, &subscriber),
	)
	handler := &testHandler{handled: make(chan struct{}, 1)}
	if err := subscriber.Subscribe(handler); err != nil {
		t.Fatal(err)
	}
	app.RequireStart()
	if err := dispatcher.Dispatch(context.Background(), testEvent{}); err != nil {
		t.Fatal(err)
	}
	app.RequireStop()

	select {
	case <-handler.handled:
	default:
		t.Fatal("accepted event was not drained during shutdown")
	}
}

type loggingHandler struct {
	handled chan struct{}
}

func (*loggingHandler) Listening() []event.Kind { return []event.Kind{"test.event"} }

// Handle logs the way the template's handlers do: through the ctx logger,
// naming the event itself.
func (h *loggingHandler) Handle(ctx context.Context, ev event.Event) {
	logging.FromContext(ctx).InfoContext(ctx, "handled", slog.String("event_kind", string(ev.Kind())))
	h.handled <- struct{}{}
}

// Intent: the handler's ctx logger carries the eventbus component, and a
// handler that names its event logs event_kind once, not twice.
func TestHandlerContextLoggerHasComponentOnly(t *testing.T) {
	var logs bytes.Buffer
	dispatcher, subscriber, err := eventbus.NewBestEffort(
		validConfig(),
		slog.New(slog.NewJSONHandler(&logs, nil)),
		observe.NopObserver(),
	)
	if err != nil {
		t.Fatal(err)
	}
	handler := &loggingHandler{handled: make(chan struct{}, 1)}
	if err = subscriber.Subscribe(handler); err != nil {
		t.Fatal(err)
	}
	startBestEffort(t, dispatcher)
	if err = dispatcher.Dispatch(context.Background(), testEvent{}); err != nil {
		t.Fatal(err)
	}
	<-handler.handled

	line := logs.String()
	if got := strings.Count(line, `"event_kind"`); got != 1 {
		t.Fatalf("event_kind logged %d times: %s", got, line)
	}
	if !strings.Contains(line, `"component":"eventbus"`) {
		t.Fatalf("log %s has no eventbus component", line)
	}
}

type traceHandler struct {
	traced chan trace.SpanContext
}

func (*traceHandler) Listening() []event.Kind { return []event.Kind{"test.event"} }

func (h *traceHandler) Handle(ctx context.Context, _ event.Event) {
	h.traced <- trace.SpanContextFromContext(ctx)
}

// Intent: a Domain Event handler continues the trace of the request that
// dispatched the event, under a span of its own, so what it does and publishes
// stays on that trace.
func TestHandlerContinuesTheDispatchersTrace(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	dispatcher, subscriber, err := eventbus.NewBestEffort(
		validConfig(),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		telemetry.NewObserver(provider),
	)
	if err != nil {
		t.Fatal(err)
	}
	handler := &traceHandler{traced: make(chan trace.SpanContext, 1)}
	if err = subscriber.Subscribe(handler); err != nil {
		t.Fatal(err)
	}
	startBestEffort(t, dispatcher)

	requestCtx, request := provider.Tracer("test").Start(context.Background(), "request")
	defer request.End()
	if err = dispatcher.Dispatch(requestCtx, testEvent{}); err != nil {
		t.Fatal(err)
	}

	got := <-handler.traced
	if got.TraceID() != request.SpanContext().TraceID() || got.SpanID() == request.SpanContext().SpanID() {
		t.Fatalf("handler span = %s/%s, want a span of its own on the request's trace %s",
			got.TraceID(), got.SpanID(), request.SpanContext().TraceID())
	}
	span := endedSpan(t, recorder, got.SpanID())
	if span.Name() != "event.inmem.handle" || span.Parent().SpanID() != request.SpanContext().SpanID() {
		t.Fatalf("handler span %q has parent %s, want event.inmem.handle under the request span %s",
			span.Name(), span.Parent().SpanID(), request.SpanContext().SpanID())
	}
}

// endedSpan waits for the span with id to end: the dispatcher ends a
// handler's span after Handle returns.
func endedSpan(t *testing.T, recorder *tracetest.SpanRecorder, id trace.SpanID) sdktrace.ReadOnlySpan {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, span := range recorder.Ended() {
			if span.SpanContext().SpanID() == id {
				return span
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("span %s did not end", id)
	return nil
}

// startBestEffort starts dispatcher and shuts it down when the test ends.
func startBestEffort(t *testing.T, dispatcher *inmem.Dispatcher) {
	t.Helper()
	if err := dispatcher.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := dispatcher.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
}
