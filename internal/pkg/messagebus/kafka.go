// Package messagebus provides the shared Kafka runtime of Integration
// Messages. NewKafka owns the client; pkg.Lifecycle runs the consumer through
// Consuming, so the consumer stops before the client closes.
package messagebus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/go-jimu/components/lifecycle"
	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/components/message"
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
	// place, after a backoff and before the rest of its partition, for up to
	// RetryMaxElapsed, then drops it; a message no retry can fix, marked
	// message.ErrPermanent or panicking its handler, it drops at once. drop
	// commits every failed message and moves on at once.
	FailurePolicy string `json:"failure-policy" toml:"failure-policy" yaml:"failure-policy"`
	// RetryMaxElapsed is how long retry keeps a failing message at the head
	// of its partition, such as "10m": size it to the dependency outage the
	// partition should ride out. Required with failure-policy retry.
	RetryMaxElapsed string `json:"retry-max-elapsed" toml:"retry-max-elapsed" yaml:"retry-max-elapsed"`
	// HandlerTimeout bounds one handling of one message, such as "5s".
	HandlerTimeout string `json:"handler-timeout" toml:"handler-timeout" yaml:"handler-timeout"`
	// MaxPollRecords caps the records of one batch. A batch must finish
	// within the 60s rebalance timeout, so MaxPollRecords × HandlerTimeout
	// stays below it.
	MaxPollRecords int `json:"max-poll-records" toml:"max-poll-records" yaml:"max-poll-records"`
}

const (
	failurePolicyRetry = "retry"
	failurePolicyDrop  = "drop"

	// rebalanceTimeout is set on the client: the consumer holds a rebalance
	// until its batch ends.
	rebalanceTimeout = 60 * time.Second
)

// Validate checks the option before NewKafka opens the client.
func (o Option) Validate() error {
	_, err := o.parse()
	return err
}

// parsedOption holds an Option's validated durations.
type parsedOption struct {
	handlerTimeout  time.Duration
	retryMaxElapsed time.Duration
}

// parse validates o and returns its parsed durations.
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
			return parsedOption{}, fmt.Errorf("kafka retry-max-elapsed %q must be positive", o.RetryMaxElapsed)
		}
		parsed.retryMaxElapsed = elapsed
	}
	return parsed, nil
}

// handlerTimeoutOf validates o but RetryMaxElapsed, and returns the parsed
// handler timeout.
func (o Option) handlerTimeoutOf() (time.Duration, error) {
	if len(o.Brokers) == 0 {
		return 0, errors.New("kafka brokers are required")
	}
	for _, broker := range o.Brokers {
		if strings.TrimSpace(broker) == "" {
			return 0, errors.New("kafka broker cannot be empty")
		}
	}
	if strings.TrimSpace(o.ClientID) == "" {
		return 0, errors.New("kafka client-id is required")
	}
	if strings.TrimSpace(o.ConsumerGroup) == "" {
		return 0, errors.New("kafka consumer-group is required")
	}
	if len(o.Topics) == 0 {
		return 0, errors.New("kafka topics are required")
	}
	for _, topic := range o.Topics {
		if strings.TrimSpace(topic) == "" {
			return 0, errors.New("kafka topic cannot be empty")
		}
	}
	switch o.FailurePolicy {
	case failurePolicyRetry, failurePolicyDrop:
	default:
		return 0, fmt.Errorf("kafka failure-policy %q must be retry or drop", o.FailurePolicy)
	}
	timeout, err := time.ParseDuration(o.HandlerTimeout)
	if err != nil {
		return 0, oops.With("option", "handler-timeout").With("value", o.HandlerTimeout).Wrap(err)
	}
	if timeout <= 0 {
		return 0, fmt.Errorf("kafka handler-timeout %q must be positive", o.HandlerTimeout)
	}
	if o.MaxPollRecords <= 0 {
		return 0, errors.New("kafka max-poll-records must be positive")
	}
	if time.Duration(o.MaxPollRecords)*timeout >= rebalanceTimeout {
		return 0, fmt.Errorf("kafka max-poll-records %d × handler-timeout %s must stay below the %s rebalance timeout",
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

// Consuming is the Kafka consumer as a lifecycle.Service, also a
// lifecycle.Exiter. Start returns once the consumer reached a broker; it
// exits on its own on a fatal poll error. Shutdown polls no more and lets the
// running handlers finish and commit; when its ctx ends first, the handlers
// are canceled and their records left for redelivery.
type Consuming struct {
	lifecycle.Service
}

// NewKafka creates the go-jimu Kafka publisher and consumer on one client,
// which it pings on start and closes on stop.
//
// The client carries trace context in the record headers (kotel): a publish
// injects the publisher's traceparent, and the consumer's handlers continue
// the producer's trace.
func NewKafka(
	fxLifecycle fx.Lifecycle,
	option Option,
	logger *slog.Logger,
	tracerProvider trace.TracerProvider,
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
	)
	if err != nil {
		client.Close()
		return KafkaOut{}, oops.With("operation", "kafka.consumer.create").Wrap(err)
	}

	// Closing the client leaves the consumer group, so a rolling deploy
	// reassigns this member's partitions at once instead of after the session
	// timeout. It closes in this stop hook, after pkg.Lifecycle has shut the
	// Relay down, because must-run handlers publish through it.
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

	// Run's ctx carries values only, the handlers' logger: Shutdown stops the
	// consumer.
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

// tracingHooks are the kgo hooks that carry trace context in record headers:
// a publish injects traceparent, and a fetched record gets the producer's
// trace on record.Context.
func tracingHooks(tracerProvider trace.TracerProvider, option Option) []kgo.Hook {
	return kotel.NewKotel(kotel.WithTracer(kotel.NewTracer(
		kotel.TracerProvider(tracerProvider),
		kotel.TracerPropagator(telemetry.Propagator),
		kotel.ClientID(option.ClientID),
		kotel.ConsumerGroup(option.ConsumerGroup),
	))).Hooks()
}

// continueRecordTrace makes a record's handlers continue the trace kotel
// extracted from its headers onto record.Context.
func continueRecordTrace(ctx context.Context, record *kgo.Record) context.Context {
	return otelobs.ContinueTrace(ctx, record.Context)
}

func failurePolicy(name string, maxElapsed time.Duration) jimukafka.FailurePolicy {
	if name == failurePolicyRetry {
		return jimukafka.RetryPolicy(jimukafka.RetryConfig{
			UnlimitedAttempts: true,
			MaxElapsed:        maxElapsed,
			// A message that panics its handler panics it on every attempt.
			Retryable: func(failure jimukafka.Error) bool {
				return jimukafka.DefaultRetryable(failure) && !errors.Is(failure.Err, jimukafka.ErrHandlerPanic)
			},
		})
	}
	return jimukafka.DropAndCommitPolicy()
}

// loggingSubscriber wraps every subscribed handler in message.Logging, so the
// runtime records each handled message at Debug. A failure is logged by the
// consumer, at Warn for a retry and Error for a dropped message.
type loggingSubscriber struct {
	subscriber message.Subscriber
	logger     *slog.Logger
}

func (s loggingSubscriber) Subscribe(handler message.Handler) error {
	return s.subscriber.Subscribe(message.Chain(handler, message.Logging(s.logger)))
}
