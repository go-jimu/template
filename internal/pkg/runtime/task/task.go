// Package task provides the shared runtime of internal tasks on asynq and
// Redis: the task.Enqueuer that Application code enqueues through, the
// task.Registrar and schema registry that bounded contexts bind Task Handlers
// to with task.Bind, and the worker that runs them.
//
// Every enqueued task carries the trace of its Enqueue ctx. Every bound Task
// Handler continues that trace under a span of its own, logs its outcome
// through the ctx's logger, and turns a panic into an error; see "Middleware"
// in package task.
//
// Module runs the worker in runtime.Lifecycle; the client closes in its Fx
// stop hook afterwards, once the Relay, whose must-run Event Handlers enqueue
// through it, has shut down.
package task

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-jimu/components/lifecycle"
	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/components/observe"
	"github.com/go-jimu/components/task"
	jimuasynq "github.com/go-jimu/contrib/task/asynq"
	"github.com/go-jimu/template/internal/pkg/runtime"
	"github.com/go-jimu/template/internal/pkg/runtime/telemetry"
	"github.com/hibiken/asynq"
	"github.com/samber/oops"
	"go.uber.org/fx"
)

// Config configures the task client and worker; durations use Go syntax.
type Config struct {
	Redis RedisConfig `json:"redis" toml:"redis" yaml:"redis"`
	// Concurrency is how many tasks the worker runs at once.
	Concurrency int `json:"concurrency" toml:"concurrency" yaml:"concurrency"`
	// ShutdownTimeout is how long shutdown waits for running tasks; one still
	// running then returns to its queue and runs again.
	ShutdownTimeout string `json:"shutdown-timeout" toml:"shutdown-timeout" yaml:"shutdown-timeout"`
}

// RedisConfig is the Redis server that holds the queues.
type RedisConfig struct {
	Addr     string `json:"addr" toml:"addr" yaml:"addr"`
	Password string `json:"password" toml:"password" yaml:"password"`
	DB       int    `json:"db" toml:"db" yaml:"db"`
}

// Validate checks Config.
func (c Config) Validate() error {
	_, err := c.parse()
	return err
}

func (c Config) parse() (time.Duration, error) {
	if c.Redis.Addr == "" {
		return 0, oops.New("task.redis.addr is required")
	}
	if c.Redis.DB < 0 {
		return 0, oops.New("task.redis.db cannot be negative")
	}
	if c.Concurrency < 1 {
		return 0, oops.New("task.concurrency must be positive")
	}
	shutdownTimeout, err := time.ParseDuration(c.ShutdownTimeout)
	if err != nil {
		return 0, oops.With("option", "task.shutdown-timeout").With("value", c.ShutdownTimeout).Wrap(err)
	}
	if shutdownTimeout <= 0 {
		return 0, oops.Errorf("task.shutdown-timeout must be positive")
	}
	return shutdownTimeout, nil
}

// Working is the task worker as a lifecycle.Service; Start pings Redis and
// Shutdown waits up to ShutdownTimeout for running tasks.
type Working struct {
	lifecycle.Service
}

// Out is what NewTask provides.
type Out struct {
	fx.Out

	Enqueuer  task.Enqueuer
	Registrar task.Registrar
	Schemas   *task.SchemaRegistry
	Working   Working
}

// NewTask creates the task client and worker on one Redis server.
func NewTask(
	fxLifecycle fx.Lifecycle,
	config Config,
	logger *slog.Logger,
	observer observe.Observer,
) (Out, error) {
	shutdownTimeout, err := config.parse()
	if err != nil {
		return Out{}, err
	}
	taskLogger := logger.With(slog.String("component", "task"))
	conn := asynq.RedisClientOpt{Addr: config.Redis.Addr, Password: config.Redis.Password, DB: config.Redis.DB}

	client := jimuasynq.NewRedisClient(conn)
	worker := jimuasynq.NewRedisWorker(conn, asynq.Config{
		Concurrency:     config.Concurrency,
		Queues:          map[string]int{"default": 1},
		ShutdownTimeout: shutdownTimeout,
		Logger:          jimuasynq.NewLogger(taskLogger),
		BaseContext: func() context.Context {
			return logging.NewContext(context.Background(), taskLogger)
		},
	})
	fxLifecycle.Append(fx.StopHook(func() error {
		if err := client.Close(); err != nil {
			return oops.With("operation", "task.client.close").Wrap(err)
		}
		return nil
	}))
	return Out{
		Enqueuer: task.PropagatingEnqueuer(client, telemetry.ObservePropagator),
		Registrar: chainingRegistrar{worker: worker, middleware: []task.Middleware{
			task.Propagating(telemetry.ObservePropagator),
			task.Observing(observer),
			task.Logging(taskLogger),
			task.Recover(),
		}},
		Schemas: task.NewSchemaRegistry(),
		Working: Working{worker},
	}, nil
}

// chainingRegistrar registers each Task Handler on the worker wrapped in the
// process's task middleware.
type chainingRegistrar struct {
	worker     task.Registrar
	middleware []task.Middleware
}

func (r chainingRegistrar) Register(handler task.Handler) error {
	return r.worker.Register(task.Chain(handler, r.middleware...))
}

// Module provides the task client, registrar, and schema registry, and runs the worker.
var Module = fx.Module(
	"internal.task",
	fx.Provide(NewTask),
	runtime.Contribute(func(working Working) runtime.Runtime {
		return runtime.Runtime{Name: "task", Stage: runtime.StageConsume, Service: working.Service}
	}),
)
