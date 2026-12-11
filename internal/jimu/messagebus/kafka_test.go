package messagebus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/go-jimu/components/message"
	"github.com/go-jimu/components/observe"
	jimukafka "github.com/go-jimu/contrib/message/kafka"
	"google.golang.org/protobuf/types/known/emptypb"
)

const testKind message.Kind = "test.v1.Empty"

type handlerStub struct{ err error }

func (handlerStub) Listening() []message.Kind { return []message.Kind{testKind} }

func (h handlerStub) Handle(context.Context, message.Message) error { return h.err }

// Every subscribed handler runs in one observed handle operation and logs each
// handled message once at Debug, returning its failure unchanged.
func TestChainingSubscriberWrapsHandlers(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		message string
		outcome observe.Outcome
	}{
		{"handled", nil, "message handled", observe.OutcomeSuccess},
		{"failed", errors.New("handler failed"), "message handler failed", observe.OutcomeError},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			var operations []observe.Operation
			var results []observe.Result
			observer := observe.ObserverFunc(func(ctx context.Context, op observe.Operation) (context.Context, func(observe.Result)) {
				operations = append(operations, op)
				return ctx, func(result observe.Result) { results = append(results, result) }
			})
			router := message.NewRouter()
			subscriber := chainingSubscriber{subscriber: router, middleware: handlerMiddleware(observer, logger)}
			if err := subscriber.Subscribe(handlerStub{err: test.err}); err != nil {
				t.Fatal(err)
			}
			integrationMessage, err := message.New(testKind, &emptypb.Empty{})
			if err != nil {
				t.Fatal(err)
			}

			if err = router.Handle(context.Background(), integrationMessage); !errors.Is(err, test.err) {
				t.Fatalf("Handle() error = %v, want %v", err, test.err)
			}
			if len(operations) != 1 || operations[0].Action != observe.ActionHandle || operations[0].ID != integrationMessage.ID() {
				t.Fatalf("operations = %+v, want one handle of %s", operations, integrationMessage.ID())
			}
			if len(results) != 1 || results[0].Outcome != test.outcome {
				t.Fatalf("results = %+v, want one %s", results, test.outcome)
			}
			if strings.Count(logs.String(), "\n") != 1 {
				t.Fatalf("logs = %q, want one record", logs.String())
			}
			var record map[string]any
			if err = json.Unmarshal(logs.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			if record["level"] != "DEBUG" || record["msg"] != test.message {
				t.Fatalf("record = %v, want DEBUG %q", record, test.message)
			}
			if record["message_id"] != integrationMessage.ID() {
				t.Fatalf("message_id = %v, want %s", record["message_id"], integrationMessage.ID())
			}
			if _, ok := record["elapsed_ms"]; !ok {
				t.Fatalf("record %v has no elapsed_ms", record)
			}
		})
	}
}

// retry retries a transient failure in place for up to retry-max-elapsed and
// drops a panic at once; drop drops every failure at once.
func TestFailurePolicy(t *testing.T) {
	transient := errors.New("db down")
	now := time.Now()
	tests := []struct {
		name    string
		policy  string
		failure jimukafka.Error
		want    jimukafka.FailureAction
	}{
		{"retry, many attempts within the budget", failurePolicyRetry,
			jimukafka.Error{Stage: jimukafka.StageHandle, Err: transient, Attempt: 100, FirstAttemptAt: now.Add(-time.Minute)},
			jimukafka.FailureActionRetry},
		{"retry, past the budget", failurePolicyRetry,
			jimukafka.Error{Stage: jimukafka.StageHandle, Err: transient, Attempt: 2, FirstAttemptAt: now.Add(-time.Hour)},
			jimukafka.FailureActionDrop},
		{"retry, a panic", failurePolicyRetry,
			jimukafka.Error{Stage: jimukafka.StageHandle, Err: &jimukafka.PanicError{Value: "nil map"}, Attempt: 1, FirstAttemptAt: now},
			jimukafka.FailureActionDrop},
		{"drop", failurePolicyDrop,
			jimukafka.Error{Stage: jimukafka.StageHandle, Err: transient, Attempt: 1, FirstAttemptAt: now},
			jimukafka.FailureActionDrop},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := failurePolicy(tt.policy, 10*time.Minute).Decide(context.Background(), tt.failure); got != tt.want {
				t.Errorf("Decide = %v, want %v", got, tt.want)
			}
		})
	}
}
