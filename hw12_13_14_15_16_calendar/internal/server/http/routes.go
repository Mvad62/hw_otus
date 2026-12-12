package internalhttp

import (
	"net/http"
	"path"
)

// apiPrefix — общий префикс всех эндпоинтов API: оставляет пространство для
// будущих версий (v2) и не конфликтует со служебными путями.
const apiPrefix = "/api/v1"

// periodMethods — пути списков «день / неделя / месяц»: у них есть только GET.
// Нужны, чтобы отдать корректный Allow: эти пути попадают под паттерн {id}.
var periodMethods = map[string]bool{"day": true, "week": true, "month": true}

// routes строит роутер HTTP API и оборачивает его middleware логирования.
//
// Используются паттерны метода+пути из net/http (Go 1.22+). Паттерны без метода
// менее специфичны, чем GET/POST над тем же путём, поэтому ловят только
// «чужие» методы и отвечают 405: без них запрос ушёл бы в заглушку "/" и
// получил 404 вместо корректного 405.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()

	// События: CRUD + листинг произвольного интервала.
	mux.HandleFunc("POST "+apiPrefix+"/events", s.handleCreateEvent)
	mux.HandleFunc("GET "+apiPrefix+"/events", s.handleListEvents)
	mux.HandleFunc("GET "+apiPrefix+"/events/{id}", s.handleGetEvent)
	mux.HandleFunc("PUT "+apiPrefix+"/events/{id}", s.handleUpdateEvent)
	mux.HandleFunc("DELETE "+apiPrefix+"/events/{id}", s.handleDeleteEvent)

	// Методы ТЗ «события на день / неделю / месяц».
	mux.HandleFunc("GET "+apiPrefix+"/events/day", s.handleListEventsByDay)
	mux.HandleFunc("GET "+apiPrefix+"/events/week", s.handleListEventsByWeek)
	mux.HandleFunc("GET "+apiPrefix+"/events/month", s.handleListEventsByMonth)

	// Защита от неверного метода на существующих путях.
	mux.HandleFunc(apiPrefix+"/events", s.methodGuard("GET, POST"))
	mux.HandleFunc(apiPrefix+"/events/{id}", s.methodGuard("GET, PUT, DELETE"))

	// Служебные пути, оставшиеся с ДЗ12.
	mux.HandleFunc("GET /hello", s.handleHello)
	mux.HandleFunc("/", s.handleRoot)

	return loggingMiddleware(s.logger, mux)
}

// methodGuard — обработчик неверного HTTP-метода для известного пути: пишет 405
// и подсказывает допустимые методы заголовком Allow.
func (s *Server) methodGuard(allow string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		allowed := allow
		if periodMethods[path.Base(r.URL.Path)] {
			allowed = http.MethodGet
		}

		w.Header().Set("Allow", allowed)
		s.logger.Warn("method not allowed", "method", r.Method, "path", r.URL.Path, "allow", allowed)
		writeError(w, s.logger, http.StatusMethodNotAllowed, "method not allowed")
	}
}
