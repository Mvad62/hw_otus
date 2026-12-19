package internalgrpc

import (
	"context"
	"fmt"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	eventv1 "github.com/fixme_my_friend/hw12_13_14_15_calendar/api/event/v1"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

// Logger — узкий контракт логирования, необходимый gRPC-серверу.
// logger.Logger удовлетворяет этому интерфейсу.
type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// Application — поверхность прикладного слоя, которую сервер отдаёт наружу
// как gRPC API. Реализована *app.App: сервер зависит от интерфейса, а не от
// кода сервера — направление зависимостей обратное (см. internal/app).
type Application interface {
	CreateEvent(ctx context.Context, event storage.Event) (storage.Event, error)
	UpdateEvent(ctx context.Context, event storage.Event) error
	DeleteEvent(ctx context.Context, id string) error
	GetEvent(ctx context.Context, id string) (storage.Event, error)
	ListEvents(ctx context.Context, userID string, start, end time.Time) ([]storage.Event, error)
	ListEventsForDay(ctx context.Context, userID string, day time.Time) ([]storage.Event, error)
	ListEventsForWeek(ctx context.Context, userID string, day time.Time) ([]storage.Event, error)
	ListEventsForMonth(ctx context.Context, userID string, day time.Time) ([]storage.Event, error)
}

// shutdownTimeout — сколько ждём завершения активных RPC при остановке.
const shutdownTimeout = 3 * time.Second

// Server оборачивает *grpc.Server: слушает адрес из конфига и корректно
// завершается по отмене контекста.
type Server struct {
	logger  Logger
	app     Application
	addr    string
	grpcSrv *grpc.Server
}

// NewServer создаёт gRPC-сервер, слушающий addr ("host:port").
func NewServer(logger Logger, app Application, addr string) *Server {
	return &Server{
		logger: logger,
		app:    app,
		addr:   addr,
	}
}

// Start поднимает слушателя, регистрирует сервис и обслуживает запросы до
// отмены ctx либо фатальной ошибки. Метод блокирующий.
func (s *Server) Start(ctx context.Context) error {
	lis, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("listen grpc on %s: %w", s.addr, err)
	}

	s.grpcSrv = grpc.NewServer(grpc.UnaryInterceptor(loggingUnaryInterceptor(s.logger)))
	eventv1.RegisterEventServiceServer(s.grpcSrv, &eventService{app: s.app})
	// Reflection нужен grpcurl и прочим отладочным клиентам, которые не знают
	// схему сервиса заранее.
	reflection.Register(s.grpcSrv)

	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("grpc server listening", "addr", s.addr)
		if err := s.grpcSrv.Serve(lis); err != nil {
			errCh <- fmt.Errorf("serve grpc: %w", err)
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		if err := s.stopWithContext(); err != nil {
			s.logger.Error("failed to stop grpc server", "err", err)
		}
		return nil
	case err := <-errCh:
		if stopErr := s.stopWithContext(); stopErr != nil {
			s.logger.Error("failed to stop grpc server", "err", stopErr)
		}
		return err
	}
}

// stopWithContext останавливает сервер с ограниченным по времени контекстом.
func (s *Server) stopWithContext() error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return s.Stop(ctx)
}

// Stop сначала пытается завершиться грациозно; если время вышло — рвёт
// соединения принудительно. Общие ресурсы (хранилище, логгер) закрывает
// вызывающий код, см. cmd/calendar/main.go.
func (s *Server) Stop(ctx context.Context) error {
	if s.grpcSrv == nil {
		return nil
	}

	stopped := make(chan struct{})
	go func() {
		s.grpcSrv.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
		return nil
	case <-ctx.Done():
		s.grpcSrv.Stop()
		<-stopped
		return fmt.Errorf("grpc shutdown: %w", ctx.Err())
	}
}
