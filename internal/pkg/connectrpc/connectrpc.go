// Package connectrpc owns the process's ConnectRPC HTTP server: one listener
// that serves every registered contract over Connect, gRPC, and gRPC-Web, plus
// gRPC's standard health-checking service (see NewServer).
//
// A contract is public or private by its proto package (proto/<context>/public
// or proto/<context>/private), not by listener. Which procedures leave the
// deployment is decided by the gateway's routes; see "Inbound protocol
// boundary" in docs/ddd/design.md.
//
// The server is a lifecycle.Service and Exiter. pkg.Lifecycle runs it in its
// lifecycle.Group through Serving, so it stops taking requests before the
// runtimes behind it shut down, and a server that stops on its own ends the
// process.
package connectrpc

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/go-jimu/template/internal/pkg/telemetry"
	"github.com/samber/oops"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
)

// LivenessService is the health-check service name that reports whether the
// process is alive: SERVING for as long as it runs. The empty service name
// reports readiness.
const LivenessService = "liveness"

// Option contains ConnectRPC server runtime settings.
type Option struct {
	// Addr is the listen address, such as ":8080".
	Addr string `json:"addr" yaml:"addr" toml:"addr"`
	// ShutdownDelay is how long the server keeps serving while it reports
	// NOT_SERVING for readiness before it closes its listener, so load balancers stop
	// routing first, such as "5s". Empty means no delay. It counts against
	// the process stop timeout.
	ShutdownDelay string `json:"shutdown-delay" yaml:"shutdown-delay" toml:"shutdown-delay"`
}

// Validate checks the ConnectRPC component's own configuration: the address
// resolves and the shutdown delay is a duration that is not negative.
func (o Option) Validate() error {
	_, err := o.shutdownDelay()
	return err
}

// shutdownDelay validates o and returns its parsed shutdown delay.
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
		return 0, fmt.Errorf("connectrpc shutdown-delay %q cannot be negative", o.ShutdownDelay)
	}
	return delay, nil
}

func (o Option) validateAddress() error {
	if strings.TrimSpace(o.Addr) == "" {
		return errors.New("connectrpc addr is required")
	}
	if _, err := net.ResolveTCPAddr("tcp", o.Addr); err != nil {
		return oops.With("option", "addr").
			With("address", o.Addr).
			With("operation", "connectrpc.address.resolve").
			Wrap(err)
	}
	return nil
}

// Server is the listener and the connect.Server that dispatches its RPCs.
// Every RPC runs through the shared interceptor (see NewCarrier).
type Server interface {
	// Registry is the connect.Server that generated code registers handlers
	// on, such as userv1connect.RegisterUserServiceHandler(s.Registry(), h),
	// for private and public contracts alike. Register before the Fx start
	// hook runs: the listener mounts routes for the services registered by
	// then, and a service registered later is never routed.
	Registry() *connect.Server
	// Address returns the bound address after startup or the configured
	// address before startup.
	Address() string
}

// ServeOut exposes the server to bounded contexts, and to pkg.Lifecycle as
// the lifecycle.Service that serves requests.
type ServeOut struct {
	fx.Out

	Server  Server
	Serving Serving
}

// Serving is the server as a lifecycle.Service, also a lifecycle.Exiter.
// Start mounts the registered procedures, binds the listener, and serves;
// Shutdown reports NOT_SERVING for readiness, keeps serving for the shutdown
// delay so load balancers stop routing, then closes the listener and drains
// requests, all within its ctx.
type Serving struct {
	lifecycle.Service
}

// server is the listener, its routes, and its connect.Server.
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
	// listener is set once Start binds it; a Start whose bind failed leaves
	// it nil, and Shutdown then has nothing to drain.
	listener net.Listener
	// exited closes when Serve returns, with exitErr set: nil after Shutdown.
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

// NewServer creates the ConnectRPC server. It serves HTTP/1.1 and unencrypted
// HTTP/2 (h2c), accepts the Connect, gRPC, and gRPC-Web protocols, and keeps
// connect-go's default 4 MiB limit per received message.
//
// It registers grpc.health.v1.Health, which Kubernetes gRPC probes and
// gateway health checks call: the empty service name reports readiness,
// SERVING from start until shutdown begins, so load balancers stop routing
// first; LivenessService reports that the process is alive.
//
// Every RPC but health checks continues the caller's trace from its
// traceparent header, or starts one, before the Carrier logs it; see "Trace
// context" in docs/ddd/design.md.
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
		// The gateway owns the trust boundary for external traffic; inside it
		// a caller's span is the parent, so one trace spans services.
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
	// The tracing interceptor is outermost, so the Carrier logs inside the span.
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

// Start mounts the registered procedures, binds the listener, and serves. It
// returns lifecycle.ErrAlreadyRunning after a Start and lifecycle.ErrStopped
// after Shutdown.
func (s *server) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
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

	s.mount()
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
	s.logger.Info("ConnectRPC server started", slog.String("address", listener.Addr().String()))
	return nil
}

// Shutdown reports NOT_SERVING for readiness, keeps serving for the shutdown
// delay so load balancers stop routing, then closes the listener and drains
// requests. ctx bounds the whole shutdown, the delay included. Later calls
// return the first call's error.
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

// Exited returns a channel closed once the server stops serving, through
// Shutdown or on its own; nil before Start.
func (s *server) Exited() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exited
}

// ExitErr returns why the server stopped serving once Exited is closed: nil
// after Shutdown, the accept loop's error otherwise.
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

// Registry returns the connect.Server that handlers register on.
func (s *server) Registry() *connect.Server {
	return s.registry
}

// mount routes every registered procedure, such as
// "/user.private.v1.UserService/Create", to the connect.Server. Paths of
// unregistered services get a 404.
func (s *server) mount() {
	connecthttp.Mount(s.mux, s.registry)
	for spec := range s.registry.Specs() {
		s.logger.Info("ConnectRPC procedure mounted", slog.String("procedure", spec.Procedure))
	}
}

// Address returns the bound address after startup or the configured address
// before startup.
func (s *server) Address() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return s.address
}
