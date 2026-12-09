// Package messagebus provides the shared runtime of Integration Messages: the
// Kafka publisher and consumer on one client, and the Inbox.
//
// Module runs the consumer in pkg.Lifecycle; the client closes in its Fx
// stop hook afterwards, once the Relay, whose must-run Event Handlers publish
// through it, has shut down. Closing it leaves the consumer group, so a
// rolling deploy reassigns partitions at once.
//
// Tracing: a publish injects the publisher's traceparent into the record
// headers, and a Message Handler continues the producer's trace. The consumer
// observes each handled record through the process's observe.Observer: one
// span over its decoding and Message Handlers, ending with its outcome.
// message.Logging logs each handled message.
package messagebus

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/go-jimu/components/lifecycle"
	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/components/message"
	"github.com/go-jimu/components/observe"
	jimukafka "github.com/go-jimu/contrib/message/kafka"
	otelobs "github.com/go-jimu/contrib/observe/otel"
	"github.com/go-jimu/template/internal/pkg/telemetry"
	"github.com/samber/oops"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/plugin/kotel"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
)

// Option configures the shared Kafka publisher and consumer.
type Option struct {
	Brokers       []string `json:"brokers" toml:"brokers" yaml:"brokers"`
	ClientID      string   `json:"client-id" toml:"client-id" yaml:"client-id"`
	ConsumerGroup string   `json:"consumer-group" toml:"consumer-group" yaml:"consumer-group"`
	Topics        []string `json:"topics" toml:"topics" yaml:"topics"`
	// FailurePolicy is retry or drop. retry handles a failed message again in
	// place, before the rest of its partition, for up to RetryMaxElapsed, then
	// drops it; it drops a message marked message.ErrPermanent or panicking
	// its Message Handler at once. drop commits every failed message at once.
	FailurePolicy string `json:"failure-policy" toml:"failure-policy" yaml:"failure-policy"`
	// RetryMaxElapsed is how long retry keeps a failing message at the head
	// of its partition, sized to the outage it should ride out; required with
	// retry.
	RetryMaxElapsed string `json:"retry-max-elapsed" toml:"retry-max-elapsed" yaml:"retry-max-elapsed"`
	// HandlerTimeout bounds one handling of one message.
	HandlerTimeout string `json:"handler-timeout" toml:"handler-timeout" yaml:"handler-timeout"`
	// MaxPollRecords caps one batch; MaxPollRecords × HandlerTimeout stays
	// below the 60s rebalance timeout.
	MaxPollRecords int `json:"max-poll-records" toml:"max-poll-records" yaml:"max-poll-records"`
}

const (
	failurePolicyRetry = "retry"
	failurePolicyDrop  = "drop"

	// rebalanceTimeout is how long the consumer holds a rebalance for its batch.
	rebalanceTimeout = 60 * time.Second
)

// Validate checks the option before NewKafka opens the client.
func (o Option) Validate() error {
	_, err := o.parse()
	return err
}

type parsedOption struct {
	handlerTimeout  time.Duration
	retryMaxElapsed time.Duration
}

func (o Option) parse() (parsedOption, error) {
	timeout, err := o.handlerTimeoutOf()
	if err != nil {
		return parsedOption{}, err
	}
	parsed := parsedOption{handlerTimeout: timeout}
	if o.FailurePolicy == failurePolicyRetry {
		elapsed, err := time.ParseDuration(o.RetryMaxElapsed)
		if err != nil {
			return parsedOption{}, oops.With("option", "retry-max-elapsed").With("value", o.RetryMaxElapsed).Wrap(err)
		}
		if elapsed <= 0 {
			return parsedOption{}, oops.Errorf("kafka retry-max-elapsed %q must be positive", o.RetryMaxElapsed)
		}
		parsed.retryMaxElapsed = elapsed
	}
	return parsed, nil
}

// handlerTimeoutOf validates every field but RetryMaxElapsed and returns the
// Message Handler timeout.
func (o Option) handlerTimeoutOf() (time.Duration, error) {
	if len(o.Brokers) == 0 {
		return 0, oops.New("kafka brokers are required")
	}
	for _, broker := range o.Brokers {
		if strings.TrimSpace(broker) == "" {
			return 0, oops.New("kafka broker cannot be empty")
		}
	}
	if strings.TrimSpace(o.ClientID) == "" {
		return 0, oops.New("kafka client-id is required")
	}
	if strings.TrimSpace(o.ConsumerGroup) == "" {
		return 0, oops.New("kafka consumer-group is required")
	}
	if len(o.Topics) == 0 {
		return 0, oops.New("kafka topics are required")
	}
	for _, topic := range o.Topics {
		if strings.TrimSpace(topic) == "" {
			return 0, oops.New("kafka topic cannot be empty")
		}
	}
	switch o.FailurePolicy {
	case failurePolicyRetry, failurePolicyDrop:
	default:
		return 0, oops.Errorf("kafka failure-policy %q must be retry or drop", o.FailurePolicy)
	}
	timeout, err := time.ParseDuration(o.HandlerTimeout)
	if err != nil {
		return 0, oops.With("option", "handler-timeout").With("value", o.HandlerTimeout).Wrap(err)
	}
	if timeout <= 0 {
		return 0, oops.Errorf("kafka handler-timeout %q must be positive", o.HandlerTimeout)
	}
	if o.MaxPollRecords <= 0 {
		return 0, oops.New("kafka max-poll-records must be positive")
	}
	if time.Duration(o.MaxPollRecords)*timeout >= rebalanceTimeout {
		return 0, oops.Errorf("kafka max-poll-records %d × handler-timeout %s must stay below the %s rebalance timeout",
			o.MaxPollRecords, timeout, rebalanceTimeout)
	}
	return timeout, nil
}

// KafkaOut provides the provider-neutral message ports, the payload registry,
// and Consuming for pkg.Lifecycle.
type KafkaOut struct {
	fx.Out

	Publisher       message.Publisher
	Subscriber      message.Subscriber
	PayloadRegistry *message.PayloadRegistry
	Consuming       Consuming
}

// Consuming is the Kafka consumer as a lifecycle.Service and lifecycle.Exiter.
//
// Start returns once the consumer reached a broker; it exits on its own on a
// fatal poll error. Shutdown lets running Message Handlers finish and commit;
// when its ctx ends first, their records are left for redelivery.
type Consuming struct {
	lifecycle.Service
}

// NewKafka creates the publisher and consumer on one client, which it pings on
// start and closes on stop.
func NewKafka(
	fxLifecycle fx.Lifecycle,
	option Option,
	logger *slog.Logger,
	tracerProvider trace.TracerProvider,
	observer observe.Observer,
) (KafkaOut, error) {
	parsed, err := option.parse()
	if err != nil {
		return KafkaOut{}, err
	}

	kafkaLogger := logger.With(slog.String("component", "messagebus.kafka"))
	client, err := jimukafka.NewClient(
		kgo.SeedBrokers(option.Brokers...),
		kgo.ClientID(option.ClientID),
		kgo.ConsumerGroup(option.ConsumerGroup),
		kgo.ConsumeTopics(option.Topics...),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.RebalanceTimeout(rebalanceTimeout),
		kgo.WithLogger(jimukafka.KgoLogger(kafkaLogger, kgo.LogLevelInfo)),
		kgo.WithHooks(tracingHooks(tracerProvider, option)...),
	)
	if err != nil {
		return KafkaOut{}, oops.With("operation", "kafka.client.create").Wrap(err)
	}

	registry := message.NewPayloadRegistry()
	consumer, err := jimukafka.NewConsumer(
		client,
		failurePolicy(option.FailurePolicy, parsed.retryMaxElapsed),
		jimukafka.WithPayloadResolver(registry),
		jimukafka.WithHandlerTimeout(parsed.handlerTimeout),
		jimukafka.WithMaxPollRecords(option.MaxPollRecords),
		jimukafka.WithLogger(kafkaLogger),
		jimukafka.WithRecordContext(continueRecordTrace),
		jimukafka.WithObserver(observer),
	)
	if err != nil {
		client.Close()
		return KafkaOut{}, oops.With("operation", "kafka.consumer.create").Wrap(err)
	}

	fxLifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if err := client.Ping(ctx); err != nil {
				return oops.With("operation", "kafka.brokers.ping").Wrap(err)
			}
			return nil
		},
		OnStop: func(context.Context) error {
			client.Close()
			return nil
		},
	})

	consuming := lifecycle.Adapt("messagebus.kafka", consumer,
		lifecycle.WithRunContext(func() context.Context {
			return logging.NewContext(context.Background(), kafkaLogger)
		}),
	)
	return KafkaOut{
		Publisher:       jimukafka.NewPublisher(client),
		Subscriber:      loggingSubscriber{subscriber: consumer, logger: kafkaLogger},
		PayloadRegistry: registry,
		Consuming:       Consuming{consuming},
	}, nil
}

// tracingHooks returns the kgo hooks that carry trace context in record headers.
func tracingHooks(tracerProvider trace.TracerProvider, option Option) []kgo.Hook {
	return kotel.NewKotel(kotel.WithTracer(kotel.NewTracer(
		kotel.TracerProvider(tracerProvider),
		kotel.TracerPropagator(telemetry.Propagator),
		kotel.ClientID(option.ClientID),
		kotel.ConsumerGroup(option.ConsumerGroup),
	))).Hooks()
}

// continueRecordTrace makes a record's Message Handlers continue the trace
// kotel put on record.Context.
func continueRecordTrace(ctx context.Context, record *kgo.Record) context.Context {
	return otelobs.ContinueTrace(ctx, record.Context)
}

func failurePolicy(name string, maxElapsed time.Duration) jimukafka.FailurePolicy {
	if name == failurePolicyRetry {
		return jimukafka.RetryPolicy(jimukafka.RetryConfig{
			UnlimitedAttempts: true,
			MaxElapsed:        maxElapsed,
			Retryable:         retryable,
		})
	}
	return jimukafka.DropAndCommitPolicy()
}

// retryable keeps the default classification but gives up on a Message Handler
// panic, which recurs on every attempt.
func retryable(failure jimukafka.Error) bool {
	return jimukafka.DefaultRetryable(failure) && !errors.Is(failure.Err, jimukafka.ErrHandlerPanic)
}

// loggingSubscriber wraps every Message Handler in message.Logging, which
// records each handled message at Debug.
type loggingSubscriber struct {
	subscriber message.Subscriber
	logger     *slog.Logger
}

func (s loggingSubscriber) Subscribe(handler message.Handler) error {
	return s.subscriber.Subscribe(message.Chain(handler, message.Logging(s.logger)))
}
