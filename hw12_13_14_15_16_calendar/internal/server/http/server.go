package internalhttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

// Logger — узкий контракт логирования, необходимый HTTP-серверу.
// logger.Logger удовлетворяет этому интерфейсу.
type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// Application — поверхность прикладного слоя, которую сервер выставляет
// наружу как HTTP API. Реализована *app.App; сервер знает только про интерфейс,
// поэтому календарь не зависит от кода серверов.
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

// Время жизни одного запроса и ожидания активного соединения при остановке.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 15 * time.Second
	shutdownTimeout   = 3 * time.Second
)

// Server оборачивает net/http и предоставляет корректный старт/остановку.
type Server struct {
	logger  Logger
	app     Application
	addr    string
	httpSrv *http.Server
}

// NewServer создаёт HTTP-сервер, слушающий addr ("host:port").
func NewServer(logger Logger, app Application, addr string) *Server {
	return &Server{
		logger: logger,
		app:    app,
		addr:   addr,
	}
}

// Start строит роутер, навешивает middleware и обслуживает запросы до
// отмены ctx либо фатальной ошибки. Метод блокирующий.
func (s *Server) Start(ctx context.Context) error {
	s.httpSrv = &http.Server{
		Addr:              s.addr,
		Handler:           s.routes(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		BaseContext:       func(_ net.Listener) context.Context { return ctx },
	}

	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("http server listening", "addr", s.addr)
		if err := s.httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("listen and serve: %w", err)
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		if err := s.stopWithContext(); err != nil {
			s.logger.Error("failed to stop http server", "err", err)
		}
		return nil
	case err := <-errCh:
		if stopErr := s.stopWithContext(); stopErr != nil {
			s.logger.Error("failed to stop http server", "err", stopErr)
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

// Stop корректно завершает приём запросов. Освобождение общих ресурсов
// (хранилище, логгер) лежит на вызывающем коде — см. cmd/calendar/main.go,
// потому что эти ресурсы разделяются с gRPC-сервером.
func (s *Server) Stop(ctx context.Context) error {
	if s.httpSrv == nil {
		return nil
	}
	if err := s.httpSrv.Shutdown(ctx); err != nil {
		s.logger.Error("http server shutdown failed", "err", err)
		return fmt.Errorf("http server shutdown: %w", err)
	}
	return nil
}
