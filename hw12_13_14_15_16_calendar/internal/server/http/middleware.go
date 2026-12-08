package internalhttp

import (
	"net"
	"net/http"
	"time"
)

// statusRecorder оборачивает http.ResponseWriter, чтобы перехватить код
// ответа и суммарный объём записанных байт — они нужны middleware-логгеру.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// Flush делегирует встроенному http.Flusher, если он поддерживается.
func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// loggingMiddleware пишет одну структурированную запись на каждый запрос со
// всеми полями из задания: IP клиента, время, метод, path, версия HTTP,
// статус, latency и user-agent.
func loggingMiddleware(logger Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		rec := &statusRecorder{ResponseWriter: w, status: 0}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}

		logger.Info("http_request",
			"ip", clientIP(r),
			"timestamp", start.Format("02/Jan/2006:15:04:05 -0700"),
			"method", r.Method,
			"path", requestTarget(r),
			"proto", r.Proto,
			"status", rec.status,
			"latency_ms", time.Since(start).Milliseconds(),
			"bytes", rec.bytes,
			"user_agent", r.UserAgent(),
		)
	})
}

// clientIP извлекает IP из непосредственного соединения. Заголовки forwarding
// не принимаются без конфигурации доверенного прокси.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// requestTarget возвращает "path" либо "path?query" — так же, как это
// выглядит в логе формата Apache из примера в задании.
func requestTarget(r *http.Request) string {
	if r.URL.RawQuery != "" {
		return r.URL.Path + "?" + r.URL.RawQuery
	}
	return r.URL.Path
}
