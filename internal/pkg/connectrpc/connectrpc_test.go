package connectrpc_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/grpchealth/v2"
	"github.com/go-jimu/components/lifecycle"
	"github.com/go-jimu/components/logging"
	otelobs "github.com/go-jimu/contrib/observe/otel"
	sharedconnectrpc "github.com/go-jimu/template/internal/pkg/connectrpc"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
	"google.golang.org/protobuf/types/known/emptypb"
)

// startServer starts the server on a random port with register applied
// before start, and returns it with its Fx app.
func startServer(t *testing.T, register func(sharedconnectrpc.Server)) (*fxtest.App, sharedconnectrpc.Server) {
	t.Helper()
	var server sharedconnectrpc.Server
	app := fxtest.New(
		t,
		fx.Supply(
			sharedconnectrpc.Option{Addr: "127.0.0.1:0"},
			slog.New(slog.NewTextHandler(io.Discard, nil)),
		),
		fx.Provide(func() trace.TracerProvider { return sdktrace.NewTracerProvider() }),
		fx.Provide(sharedconnectrpc.NewServer),
		fx.Invoke(func(lifecycle fx.Lifecycle, serving sharedconnectrpc.Serving) {
			lifecycle.Append(fx.StartStopHook(serving.Start, serving.Shutdown))
		}),
		fx.Invoke(register),
		fx.Populate(&server),
	)
	app.RequireStart()
	return app, server
}

func status(t *testing.T, method, url string) int {
	t.Helper()
	return send(t, method, url, nil)
}

// send makes one request; a POST is a Connect unary call with an empty JSON
// message.
func send(t *testing.T, method, url string, header http.Header) int {
	t.Helper()
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader("{}")
	}
	request, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
	}
	for key, values := range header {
		request.Header[key] = values
	}
	response, err := (&http.Client{Timeout: time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	return response.StatusCode
}

// health returns the status a grpc.health.v1 Check reports for service; the
// empty service is readiness. client defaults to an HTTP/1.1 Connect client.
func health(t *testing.T, base, service string, options ...connecthttp.Option) grpchealth.Status {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	client := grpchealth.NewClient(connect.NewClient(connecthttp.NewTransport(http.DefaultClient, base, options...)))
	response, err := client.Check(ctx, &grpchealth.CheckRequest{Service: service})
	if err != nil {
		t.Fatalf("health check %q: %v", service, err)
	}
	return response.Status
}

// register adds a unary procedure, such as "/test.v1.Service/Call", that
// answers an empty message.
func register(server sharedconnectrpc.Server, procedure string) {
	server.Registry().Register(connect.Method{
		Spec: connect.Spec{StreamType: connect.StreamTypeUnary, Procedure: procedure},
		Handler: func(_ context.Context, _ connect.Spec, stream connect.ServerStream) error {
			if err := stream.Receive(&emptypb.Empty{}); err != nil {
				return err
			}
			return stream.Send(&emptypb.Empty{})
		},
	})
}

// Intent: public and private are contracts, not listeners: one listener
// serves every registered contract and the probes, and the gateway's routes
// decide which contracts leave the deployment.
func TestOneListenerServesEveryContract(t *testing.T) {
	app, server := startServer(t, func(server sharedconnectrpc.Server) {
		register(server, "/test.private.v1.Service/Call")
		register(server, "/test.public.v1.Service/Call")
	})
	defer app.RequireStop()

	base := "http://" + server.Address()
	for _, procedure := range []string{"/test.private.v1.Service/Call", "/test.public.v1.Service/Call"} {
		if got := status(t, http.MethodPost, base+procedure); got != http.StatusOK {
			t.Errorf("POST %s = %d, want 200", procedure, got)
		}
	}
	for _, service := range []string{"", sharedconnectrpc.LivenessService} {
		if got := health(t, base, service); got != grpchealth.StatusServing {
			t.Errorf("health %q = %v, want serving", service, got)
		}
	}
}

// Intent: Kubernetes gRPC probes and gRPC clients speak HTTP/2 without TLS
// and without an upgrade (prior knowledge), so the listener serves h2c.
func TestServerSpeaksGRPCOverH2C(t *testing.T) {
	app, server := startServer(t, func(sharedconnectrpc.Server) {})
	defer app.RequireStop()

	var protocols http.Protocols
	protocols.SetUnencryptedHTTP2(true)
	h2c := &http.Client{Transport: &http.Transport{Protocols: &protocols}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	client := grpchealth.NewClient(connect.NewClient(
		connecthttp.NewTransport(h2c, "http://"+server.Address(), connecthttp.WithGRPC())))
	response, err := client.Check(ctx, &grpchealth.CheckRequest{})
	if err != nil {
		t.Fatalf("gRPC health check over h2c: %v", err)
	}
	if response.Status != grpchealth.StatusServing {
		t.Fatalf("status = %v, want serving", response.Status)
	}
}

// Intent: a server routes the procedures registered before start, an
// unknown method of a registered service is Connect's unimplemented (501),
// and other paths are not found.
func TestServerRouting(t *testing.T) {
	app, server := startServer(t, func(server sharedconnectrpc.Server) {
		register(server, "/test.v1.Service/Call")
	})
	defer app.RequireStop()

	base := "http://" + server.Address()
	tests := []struct {
		method, path string
		want         int
	}{
		{http.MethodPost, "/test.v1.Service/Call", http.StatusOK},
		{http.MethodPost, "/test.v1.Service/Unknown", http.StatusNotImplemented},
		{http.MethodPost, "/unknown.v1.Service/Call", http.StatusNotFound},
		{http.MethodGet, "/healthz", http.StatusNotFound},
	}
	for _, test := range tests {
		if got := status(t, test.method, base+test.path); got != test.want {
			t.Errorf("%s %s status = %d, want %d", test.method, test.path, got, test.want)
		}
	}
}

// syncBuffer is a log destination safe to write from server goroutines.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Intent: every RPC runs through the shared interceptor inside a span that
// continues the caller's traceparent, so its access log carries the caller's
// trace ID and one trace spans services.
func TestServerRunsTheSharedInterceptor(t *testing.T) {
	var logs syncBuffer
	logger := slog.New(logging.NewHandler(slog.NewJSONHandler(&logs, nil),
		logging.WithHandleFunc(otelobs.LogAttrs)))
	out, err := sharedconnectrpc.NewServer(sharedconnectrpc.Option{Addr: "127.0.0.1:0"},
		logger, sdktrace.NewTracerProvider())
	if err != nil {
		t.Fatal(err)
	}
	register(out.Server, "/test.private.v1.Service/Call")
	register(out.Server, "/test.public.v1.Service/Call")
	if err = out.Serving.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, procedure := range []string{"/test.private.v1.Service/Call", "/test.public.v1.Service/Call"} {
		url := "http://" + out.Server.Address() + procedure
		header := http.Header{"Traceparent": {"00-" + callerTraceID + "-00f067aa0ba902b7-01"}}
		if got := send(t, http.MethodPost, url, header); got != http.StatusOK {
			t.Fatalf("POST %s = %d, want 200", url, got)
		}
	}
	if err = out.Serving.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}

	for _, procedure := range []string{"/test.private.v1.Service/Call", "/test.public.v1.Service/Call"} {
		var line string
		for _, candidate := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
			if strings.Contains(candidate, `"msg":"request complete"`) &&
				strings.Contains(candidate, `"operation":"`+procedure+`"`) {
				line = candidate
			}
		}
		if !strings.Contains(line, `"trace_id":"`+callerTraceID+`"`) || !strings.Contains(line, `"span_id":"`) {
			t.Errorf("access log of %s = %s, want trace_id %s and a span_id:\n%s", procedure, line, callerTraceID, logs.String())
		}
	}
}

// callerTraceID is the trace ID a caller sends in traceparent.
const callerTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"

// Intent: stopping takes the listener down.
func TestServerShutsDown(t *testing.T) {
	app, server := startServer(t, func(sharedconnectrpc.Server) {})
	app.RequireStop()

	transport := &http.Transport{DisableKeepAlives: true}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: time.Second}
	if _, err := client.Get("http://" + server.Address() + "/"); err == nil {
		t.Errorf("%s still serves after shutdown", server.Address())
	}
}

// startDirect starts the server without Fx, so a test can call Shutdown with
// its own ctx.
func startDirect(t *testing.T, delay string) (sharedconnectrpc.ServeOut, func(context.Context) error) {
	t.Helper()
	out, err := sharedconnectrpc.NewServer(sharedconnectrpc.Option{
		Addr: "127.0.0.1:0", ShutdownDelay: delay,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)), sdktrace.NewTracerProvider())
	if err != nil {
		t.Fatal(err)
	}
	register(out.Server, "/test.public.v1.Service/Call")
	if err = out.Serving.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			_ = out.Serving.Shutdown(context.Background())
		}
	})
	return out, func(ctx context.Context) error {
		stopped = true
		return out.Serving.Shutdown(ctx)
	}
}

// Intent: on stop, the server reports not ready for shutdown-delay while
// still serving requests, so load balancers stop routing before the listener
// closes and no client meets a refused connection.
func TestShutdownDelayKeepsServingWhileNotReady(t *testing.T) {
	const delay = 400 * time.Millisecond
	out, stop := startDirect(t, delay.String())
	base := "http://" + out.Server.Address()

	started := time.Now()
	done := make(chan error, 1)
	go func() { done <- stop(context.Background()) }()

	deadline := time.Now().Add(delay / 2)
	for health(t, base, "") != grpchealth.StatusNotServing {
		if time.Now().After(deadline) {
			t.Fatal("readiness still serving after stop began")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := health(t, base, sharedconnectrpc.LivenessService); got != grpchealth.StatusServing {
		t.Errorf("liveness = %v during the delay, want serving: the process is alive", got)
	}
	if got := status(t, http.MethodPost, base+"/test.public.v1.Service/Call"); got != http.StatusOK {
		t.Errorf("request during the delay = %d, want 200: the listener must still serve", got)
	}

	if err := <-done; err != nil {
		t.Fatalf("stop error = %v", err)
	}
	if elapsed := time.Since(started); elapsed < delay {
		t.Errorf("stop returned after %v, before the %v delay", elapsed, delay)
	}
}

// Intent: the delay counts against the stop deadline: a stop ctx that ends
// first cuts the delay short instead of overrunning Fx's StopTimeout.
func TestShutdownDelayEndsWithStopContext(t *testing.T) {
	_, stop := startDirect(t, "10s")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	started := time.Now()
	_ = stop(ctx)
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("stop took %v with a 100ms ctx and a 10s delay", elapsed)
	}
}

// Intent: the server reports its exit to the lifecycle.Group that runs it:
// no exit before Start, and a clean one, with no error, after Shutdown.
func TestServerReportsItsExit(t *testing.T) {
	out, stop := startDirect(t, "0s")
	exiter, ok := out.Serving.Service.(lifecycle.Exiter)
	if !ok {
		t.Fatal("Serving is not a lifecycle.Exiter: a Group cannot tell it stopped")
	}
	exited := exiter.Exited()
	select {
	case <-exited:
		t.Fatal("Exited closed while serving")
	default:
	}
	if err := stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("Exited did not close after Shutdown")
	}
	if err := exiter.ExitErr(); err != nil {
		t.Fatalf("ExitErr() = %v after Shutdown, want nil", err)
	}
	if err := out.Serving.Start(context.Background()); !errors.Is(err, lifecycle.ErrStopped) {
		t.Fatalf("Start() after Shutdown = %v, want %v", err, lifecycle.ErrStopped)
	}
}

// Intent: a server that never started has nothing to report or drain.
func TestServerBeforeStart(t *testing.T) {
	out, err := sharedconnectrpc.NewServer(sharedconnectrpc.Option{Addr: "127.0.0.1:0"},
		slog.New(slog.NewTextHandler(io.Discard, nil)), sdktrace.NewTracerProvider())
	if err != nil {
		t.Fatal(err)
	}
	if exited := out.Serving.Service.(lifecycle.Exiter).Exited(); exited != nil {
		t.Fatal("Exited() is not nil before Start")
	}
	if err = out.Serving.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// Intent: a server whose listener failed to bind serves nothing, so its
// Shutdown returns at once instead of waiting out the shutdown delay.
func TestServerShutdownAfterFailedBind(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	out, err := sharedconnectrpc.NewServer(sharedconnectrpc.Option{
		Addr: occupied.Addr().String(), ShutdownDelay: "1m",
	}, slog.New(slog.NewTextHandler(io.Discard, nil)), sdktrace.NewTracerProvider())
	if err != nil {
		t.Fatal(err)
	}
	if err = out.Serving.Start(context.Background()); err == nil {
		t.Fatal("Start() bound an occupied address")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err = out.Serving.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown() = %v, want nil at once", err)
	}
	if ctx.Err() != nil {
		t.Fatal("Shutdown() waited out the shutdown delay")
	}
}
