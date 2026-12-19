package internalgrpc

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventv1 "github.com/fixme_my_friend/hw12_13_14_15_calendar/api/event/v1"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/app"
	memorystorage "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage/memory"
)

// serverAddr — адрес для тестов настоящего слушателя: порт отличен от 8080 и
// 8090 из конфига, чтобы не конфликтовать с запущенным локально сервисом.
const serverAddr = "127.0.0.1:19090"

// TestServerServesOverTCP проверяет обвязку gRPC-сервера: слушатель, регистрацию
// сервиса, интерцептор и грациозное завершение по отмене контекста.
func TestServerServesOverTCP(t *testing.T) {
	logg := &testLogger{}
	srv := NewServer(logg, app.New(logg, memorystorage.New()), serverAddr)

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Start(ctx) }()

	if !waitListening(t, serverAddr, 5*time.Second) {
		cancel()
		t.Fatalf("server is not accepting connections on %s", serverAddr)
	}

	conn, err := grpc.NewClient("dns:///"+serverAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	client := eventv1.NewEventServiceClient(conn)

	created, err := client.CreateEvent(ctx, &eventv1.CreateEventRequest{
		Event: &eventv1.Event{
			Title:    "живой сервер",
			Start:    timestamppb.New(at(2026, time.May, 1, 10)),
			Duration: durationpb.New(time.Hour),
			UserId:   "u1",
		},
	})
	if err != nil {
		t.Fatalf("CreateEvent over TCP: %v", err)
	}
	id := created.GetEvent().GetId()
	if id == "" {
		t.Fatal("server must assign an id")
	}

	got, err := client.GetEvent(ctx, &eventv1.GetEventRequest{Id: id})
	if err != nil {
		t.Fatalf("GetEvent over TCP: %v", err)
	}
	if got.GetEvent().GetTitle() != "живой сервер" {
		t.Fatalf("GetEvent = %+v", got.GetEvent())
	}

	// Остановка: отмена контекста должна завершить Start без ошибки.
	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("Start returned %v, want nil after ctx cancel", err)
	}
	if err := conn.Close(); err != nil {
		t.Errorf("close connection: %v", err)
	}
	if !logg.has("grpc_request") {
		t.Error("the logging interceptor must be wired into the server")
	}
}

// TestServerStartWithBusyPort проверяет, что занятый порт превращается в ошибку
// запуска, а не в тихий отказ сервера.
func TestServerStartWithBusyPort(t *testing.T) {
	lis, err := net.Listen("tcp", serverAddr)
	if err != nil {
		t.Skipf("cannot reserve %s: %v", serverAddr, err)
	}
	defer func() { _ = lis.Close() }()

	logg := &testLogger{}
	if err := NewServer(logg, app.New(logg, memorystorage.New()), serverAddr).Start(context.Background()); err == nil {
		t.Fatal("Start must fail when the port is already in use")
	}
}

// TestServerStopWithoutStart гарантирует, что остановка незапущенного сервера
// безопасна — main вызывает Stop на обоих серверах.
func TestServerStopWithoutStart(t *testing.T) {
	srv := NewServer(&testLogger{}, app.New(&testLogger{}, memorystorage.New()), serverAddr)
	if err := srv.Stop(context.Background()); err != nil {
		t.Fatalf("Stop without Start = %v, want nil", err)
	}
}

// waitListening ждёт, пока на addr начнёт приниматься TCP-соединения.
func waitListening(t *testing.T, addr string, timeout time.Duration) bool {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}
