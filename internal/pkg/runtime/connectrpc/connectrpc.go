// Package connectrpc owns the process's one ConnectRPC listener: it serves
// every registered contract over Connect, gRPC, and gRPC-Web, plus
// grpc.health.v1.Health.
//
// A contract is public or private by its proto package, not by listener: the
// gateway in front of the service authenticates external callers and routes
// only *.public.v* packages in.
//
// Health: readiness, the empty service name, is SERVING from Start until
// Shutdown begins; LivenessService is SERVING while the process runs.
//
// Interceptors: tracing runs outermost and continues the caller's
// traceparent, since the gateway owns the trust boundary; health checks are
// not traced. The Carrier runs inside the span.
//
// runtime.Lifecycle runs the server through Serving, so it stops taking requests
// before the runtimes behind it shut down, and a server that stops on its own
// ends the process.
package connectrpc

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/grpchealth/v2"
	"connectrpc.com/otelconnect"
	"github.com/go-jimu/components/lifecycle"
	"github.com/go-jimu/template/internal/pkg/runtime/telemetry"
	"github.com/samber/oops"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
)

// LivenessService is the health-check service name that reports liveness.
const LivenessService = "liveness"

// Option configures the server.
type Option struct {
	Addr string `json:"addr" yaml:"addr" toml:"addr"`
	// ShutdownDelay is how long the server keeps serving after readiness
	// turns NOT_SERVING, so load balancers stop routing first; empty means
	// none.
	ShutdownDelay string `json:"shutdown-delay" yaml:"shutdown-delay" toml:"shutdown-delay"`
}

// Validate checks that Addr resolves and ShutdownDelay is a non-negative
// duration.
func (o Option) Validate() error {
	_, err := o.shutdownDelay()
	return err
}

func (o Option) shutdownDelay() (time.Duration, error) {
	if err := o.validateAddress(); err != nil {
		return 0, err
	}
	if o.ShutdownDelay == "" {
		return 0, nil
	}
	delay, err := time.ParseDuration(o.ShutdownDelay)
	if err != nil {
		return 0, oops.With("option", "shutdown-delay").With("value", o.ShutdownDelay).Wrap(err)
	}
	if delay < 0 {
		return 0, oops.Errorf("connectrpc shutdown-delay %q cannot be negative", o.ShutdownDelay)
	}
	return delay, nil
}

func (o Option) validateAddress() error {
	if strings.TrimSpace(o.Addr) == "" {
		return oops.New("connectrpc addr is required")
	}
	if _, err := net.ResolveTCPAddr("tcp", o.Addr); err != nil {
		return oops.With("option", "addr").
			With("address", o.Addr).
			With("operation", "connectrpc.address.resolve").
			Wrap(err)
	}
	return nil
}

// Server is what bounded contexts register their RPC Handlers on.
type Server interface {
	// Registry is the connect.Server that generated code registers RPC
	// Handlers on; Start mounts only the services registered before it.
	Registry() *connect.Server
	// Address returns the bound address after Start, the configured one before.
	Address() string
}

// ServeOut provides the server as Server to bounded contexts and as Serving to
// runtime.Lifecycle.
type ServeOut struct {
	fx.Out

	Server  Server
	Serving Serving
}

// Serving is the server as a lifecycle.Service and lifecycle.Exiter.
//
// Start mounts the registered procedures, binds the listener, and serves; it
// returns lifecycle.ErrAlreadyRunning after a Start and lifecycle.ErrStopped
// after Shutdown. Shutdown turns readiness NOT_SERVING, waits the shutdown
// delay, then drains requests, all within its ctx; later calls return the
// first call's error.
type Serving struct {
	lifecycle.Service
}

type server struct {
	logger        *slog.Logger
	shutdownDelay time.Duration
	health        *grpchealth.StaticChecker
	address       string
	registry      *connect.Server
	mux           *http.ServeMux
	httpServer    *http.Server

	mu      sync.Mutex
	started bool
	stopped bool
	// listener stays nil until Start binds it.
	listener net.Listener
	// exited closes when Serve returns, after exitErr is set.
	exited  chan struct{}
	exitErr error

	shutdownOnce sync.Once
	shutdownErr  error
}

var (
	_ Server            = (*server)(nil)
	_ lifecycle.Service = (*server)(nil)
	_ lifecycle.Exiter  = (*server)(nil)
)

// NewServer creates the server over HTTP/1.1 and h2c with connect-go's default 4
// MiB message limit.
func NewServer(
	option Option,
	logger *slog.Logger,
	tracerProvider trace.TracerProvider,
) (ServeOut, error) {
	shutdownDelay, err := option.shutdownDelay()
	if err != nil {
		return ServeOut{}, err
	}
	tracing, err := otelconnect.NewServerInterceptor(
		otelconnect.WithTracerProvider(tracerProvider),
		otelconnect.WithPropagator(telemetry.Propagator),
		otelconnect.WithTrustRemote(),
		otelconnect.WithoutMetrics(),
		otelconnect.WithFilter(func(_ context.Context, spec connect.Spec) bool {
			return !strings.HasPrefix(spec.Procedure, healthProcedurePrefix)
		}),
	)
	if err != nil {
		return ServeOut{}, oops.With("operation", "connectrpc.tracing").Wrap(err)
	}
	health := grpchealth.NewStaticChecker(LivenessService)
	health.SetStatus("", grpchealth.StatusNotServing)
	registry := connect.NewServer(tracing, NewCarrier(logger).Intercept())
	grpchealth.Register(registry, health)

	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	mux := http.NewServeMux()
	s := &server{
		logger:        logger,
		shutdownDelay: shutdownDelay,
		health:        health,
		address:       option.Addr,
		registry:      registry,
		mux:           mux,
		httpServer: &http.Server{
			Addr:              option.Addr,
			Handler:           mux,
			Protocols:         &protocols,
			ReadHeaderTimeout: 3 * time.Second,
			IdleTimeout:       60 * time.Second,
			MaxHeaderBytes:    16 * 1024,
		},
	}
	return ServeOut{Server: s, Serving: Serving{s}}, nil
}

func (s *server) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return oops.Wrap(err)
	}
	s.mu.Lock()
	switch {
	case s.stopped:
		s.mu.Unlock()
		return lifecycle.ErrStopped
	case s.started:
		s.mu.Unlock()
		return lifecycle.ErrAlreadyRunning
	}
	s.started = true
	s.mu.Unlock()

	s.mount(ctx)
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", s.address)
	if err != nil {
		return oops.With("address", s.address).
			With("operation", "connectrpc.listen").
			Wrap(err)
	}
	exited := make(chan struct{})
	s.mu.Lock()
	s.listener = listener
	s.exited = exited
	s.mu.Unlock()
	go s.serve(listener, exited)
	s.health.SetStatus("", grpchealth.StatusServing)
	s.logger.InfoContext(ctx, "ConnectRPC server started", slog.String("address", listener.Addr().String()))
	return nil
}

func (s *server) Shutdown(ctx context.Context) error {
	s.shutdownOnce.Do(func() {
		s.mu.Lock()
		s.stopped = true
		serving := s.listener != nil
		s.mu.Unlock()
		if serving {
			s.shutdownErr = s.drain(ctx)
		}
	})
	return s.shutdownErr
}

func (s *server) drain(ctx context.Context) error {
	s.health.SetStatus("", grpchealth.StatusNotServing)
	if s.shutdownDelay > 0 {
		s.logger.InfoContext(ctx, "ConnectRPC server not ready, closing after delay",
			slog.Int64("shutdown_delay_ms", s.shutdownDelay.Milliseconds()))
		timer := time.NewTimer(s.shutdownDelay)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
		}
	}
	if err := s.httpServer.Shutdown(ctx); err != nil {
		return oops.With("operation", "connectrpc.shutdown").Wrap(err)
	}
	return nil
}

// Exited returns a channel closed once the server stops serving, or nil before
// Start.
func (s *server) Exited() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exited
}

// ExitErr returns the accept loop's error once Exited is closed, or nil after
// Shutdown.
func (s *server) ExitErr() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitErr
}

func (s *server) serve(listener net.Listener, exited chan struct{}) {
	err := s.httpServer.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	} else {
		err = oops.With("operation", "connectrpc.serve").Wrap(err)
	}
	s.mu.Lock()
	s.exitErr = err
	s.mu.Unlock()
	close(exited)
}

func (s *server) Registry() *connect.Server {
	return s.registry
}

// mount routes every registered procedure to the connect.Server; other paths get
// a 404.
func (s *server) mount(ctx context.Context) {
	connecthttp.Mount(s.mux, s.registry)
	for spec := range s.registry.Specs() {
		s.logger.InfoContext(ctx, "ConnectRPC procedure mounted", slog.String("procedure", spec.Procedure))
	}
}

func (s *server) Address() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return s.address
}
