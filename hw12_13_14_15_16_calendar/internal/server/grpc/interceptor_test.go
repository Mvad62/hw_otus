package internalgrpc

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// loggedLatency вытаскивает значение latency_ms из записи, собранной testLogger.
func loggedLatency(t *testing.T, record string) int64 {
	t.Helper()

	_, after, ok := strings.Cut(record, "latency_ms ")
	if !ok {
		t.Fatalf("record %q has no latency_ms field", record)
	}
	value, _, _ := strings.Cut(after, "]")
	latency, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		t.Fatalf("latency_ms = %q: %v", value, err)
	}
	return latency
}

// callWith прогоняет один unary-вызов через интерцептор с указанным исходом.
func callWith(t *testing.T, logg *testLogger, method string, handler grpc.UnaryHandler) {
	t.Helper()

	ctx := peer.NewContext(context.Background(), &peer.Peer{
		Addr: &net.TCPAddr{IP: net.ParseIP("203.0.113.9"), Port: 41234},
	})

	// Ошибка обработчика — штатный исход вызова, проверять её здесь не нужно.
	_, _ = loggingUnaryInterceptor(logg)(ctx, "request", &grpc.UnaryServerInfo{FullMethod: method}, handler)
}

func TestLoggingUnaryInterceptorSuccess(t *testing.T) {
	logg := &testLogger{}
	const method = "/event.v1.EventService/GetEvent"

	callWith(t, logg, method, func(context.Context, any) (any, error) { return "response", nil })

	if len(logg.records) != 1 {
		t.Fatalf("records = %d, want exactly one per RPC", len(logg.records))
	}
	for _, want := range []string{"grpc_request", method, "203.0.113.9", "OK", "timestamp", "latency_ms"} {
		if !logg.has(want) {
			t.Errorf("record %q must contain %q", logg.records[0], want)
		}
	}
}

func TestLoggingUnaryInterceptorErrorStatus(t *testing.T) {
	logg := &testLogger{}

	callWith(t, logg, "/event.v1.EventService/DeleteEvent",
		func(context.Context, any) (any, error) { return nil, status.Error(codes.NotFound, "event not found") })

	if !logg.has("NotFound") {
		t.Fatalf("a failed RPC must be logged with its status code; got %q", logg.records)
	}
}

func TestLoggingUnaryInterceptorReturnsHandlerResult(t *testing.T) {
	logg := &testLogger{}
	wantErr := status.Error(codes.InvalidArgument, "id is required")

	got, err := loggingUnaryInterceptor(logg)(context.Background(), "request",
		&grpc.UnaryServerInfo{FullMethod: "/event.v1.EventService/ListEvents"},
		func(context.Context, any) (any, error) { return "payload", wantErr })
	if got != "payload" {
		t.Fatalf("response = %v, want payload", got)
	}
	if err != wantErr {
		t.Fatalf("interceptor must pass the error through, got %v", err)
	}
}

func TestPeerAddress(t *testing.T) {
	if got := peerAddress(context.Background()); got != "unknown" {
		t.Fatalf("peerAddress without peer = %q, want unknown", got)
	}

	withPort := peer.NewContext(context.Background(), &peer.Peer{
		Addr: &net.TCPAddr{IP: net.ParseIP("198.51.100.7"), Port: 52000},
	})
	if got := peerAddress(withPort); got != "198.51.100.7" {
		t.Fatalf("peerAddress must drop the port, got %q", got)
	}

	// Адрес без host:port возвращается как есть.
	plain := peer.NewContext(context.Background(), &peer.Peer{Addr: pipeAddr{}})
	if got := peerAddress(plain); got != "shared-memory" {
		t.Fatalf("peerAddress without host:port = %q, want shared-memory", got)
	}
}

func TestLoggingUnaryInterceptorMeasuresLatency(t *testing.T) {
	logg := &testLogger{}

	callWith(t, logg, "/event.v1.EventService/ListEvents",
		func(context.Context, any) (any, error) {
			time.Sleep(5 * time.Millisecond)
			return nil, nil
		})

	if latency := loggedLatency(t, logg.records[0]); latency < 1 {
		t.Fatalf("latency_ms = %d, want the handler duration to be measured", latency)
	}
}

// pipeAddr — сетевой адрес без разделённых хоста и порта.
type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "shared-memory" }
