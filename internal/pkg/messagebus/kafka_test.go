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
	jimukafka "github.com/go-jimu/contrib/message/kafka"
	"google.golang.org/protobuf/types/known/emptypb"
)

const testKind message.Kind = "test.v1.Empty"

type handlerStub struct{ err error }

func (handlerStub) Listening() []message.Kind { return []message.Kind{testKind} }

func (h handlerStub) Handle(context.Context, message.Message) error { return h.err }

// Intent: every handler subscribed through the runtime is wrapped in
// message.Logging, so each handled message gets one Debug record, and a
// failure is returned unchanged for the consumer's failure policy to log.
func TestLoggingSubscriberWrapsHandlers(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		message string
	}{
		{"handled", nil, "message handled"},
		{"failed", errors.New("handler failed"), "message handler failed"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			router := message.NewRouter()
			if err := (loggingSubscriber{subscriber: router, logger: logger}).Subscribe(handlerStub{err: test.err}); err != nil {
				t.Fatal(err)
			}
			integrationMessage, err := message.New(testKind, &emptypb.Empty{})
			if err != nil {
				t.Fatal(err)
			}

			if err = router.Handle(context.Background(), integrationMessage); !errors.Is(err, test.err) {
				t.Fatalf("Handle() error = %v, want %v", err, test.err)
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

// Intent: failure-policy retry retries a transient handler failure in place
// for up to retry-max-elapsed, at any attempt, and drops a panic at once;
// drop drops every failure at once.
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
