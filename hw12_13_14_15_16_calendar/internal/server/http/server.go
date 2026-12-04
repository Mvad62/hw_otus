package internalhttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

// Logger — узкий контракт логирования, необходимый HTTP-серверу.
// logger.Logger удовлетворяет этому интерфейсу.
type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// Application — минимальная поверхность прикладного слоя, нужная HTTP-серверу
// на этом этапе. Специально оставлена маленькой — ДЗ13/14 расширят её.
type Application interface {
	// Ping — заглушка для /hello, подтверждающая связность со слоем app.
	// Побочных эффектов не имеет.
	Ping() string
}

// Server оборачивает net/http и предоставляет корректный старт/остановку.
type Server struct {
	logger  Logger
	app     Application
	addr    string
	httpSrv *http.Server
	onStop  []func(ctx context.Context) error
}

// NewServer создаёт HTTP-сервер, слушающий addr ("host:port").
func NewServer(logger Logger, app Application, addr string) *Server {
	return &Server{
		logger: logger,
		app:    app,
		addr:   addr,
		onStop: nil,
	}
}

// RegisterOnStop добавляет функцию очистки, вызываемую после остановки
// слушателя (например, для закрытия соединения с хранилищем).
func (s *Server) RegisterOnStop(fn func(ctx context.Context) error) {
	s.onStop = append(s.onStop, fn)
}

// Start строит роутер, навешивает middleware и обслуживает запросы до
// отмены ctx либо фатальной ошибки. Метод блокирующий.
func (s *Server) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", s.handleHello)
	mux.HandleFunc("/", s.handleRoot)

	handler := loggingMiddleware(s.logger, mux)

	s.httpSrv = &http.Server{
		Addr:              s.addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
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
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer shutdownCancel()
		if err := s.Stop(shutdownCtx); err != nil {
			s.logger.Error("failed to stop http server", "err", err)
		}
		return nil
	case err := <-errCh:
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer shutdownCancel()
		if stopErr := s.Stop(shutdownCtx); stopErr != nil {
			s.logger.Error("failed to stop http server", "err", stopErr)
		}
		return err
	}
}

// Stop корректно завершает сервер и вызывает зарегистрированные cleanup-хуки.
func (s *Server) Stop(ctx context.Context) error {
	var stopErr error
	if s.httpSrv != nil {
		if err := s.httpSrv.Shutdown(ctx); err != nil {
			s.logger.Error("http server shutdown failed", "err", err)
			stopErr = err
		}
	}
	for _, fn := range s.onStop {
		if err := fn(ctx); err != nil {
			s.logger.Error("on-stop hook failed", "err", err)
			if stopErr == nil {
				stopErr = err
			}
		}
	}
	return stopErr
}

func (s *Server) handleHello(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w, "Hello, world! %s\n", s.app.Ping())
	_ = r
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("calendar\n"))
}
