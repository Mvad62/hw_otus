package internalhttp

import (
	"context"
	"net/http"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

// handleHello — демонстрационный эндпоинт, оставшийся со времён ДЗ12.
func (s *Server) handleHello(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("Hello, world!\n"))
}

// handleRoot — корневой путь: короткая заглушка, всё остальное без
// зарегистрированного маршрута отдаёт 404.
func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("calendar\n"))
}

// handleCreateEvent — POST /api/v1/events.
// ID назначается приложением, если клиент не прислал свой.
func (s *Server) handleCreateEvent(w http.ResponseWriter, r *http.Request) {
	req, ok := s.bindEvent(w, r, "create event")
	if !ok {
		return
	}

	event, err := s.app.CreateEvent(r.Context(), req.toDomain())
	if err != nil {
		s.writeDomainError(w, "create event", err)
		return
	}
	writeJSON(w, s.logger, http.StatusCreated, newEventResponse(event))
}

// handleUpdateEvent — PUT /api/v1/events/{id}. ID из path главный, тело
// описывает новое состояние события.
func (s *Server) handleUpdateEvent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	req, ok := s.bindEvent(w, r, "update event")
	if !ok {
		return
	}
	if req.ID != "" && req.ID != id {
		s.logger.Warn("update event id mismatch", "path_id", id, "body_id", req.ID)
		writeError(w, s.logger, http.StatusBadRequest, "id in the body must match id in the path")
		return
	}
	req.ID = id

	event := req.toDomain()
	if err := s.app.UpdateEvent(r.Context(), event); err != nil {
		s.writeDomainError(w, "update event", err)
		return
	}
	writeJSON(w, s.logger, http.StatusOK, newEventResponse(event))
}

// handleDeleteEvent — DELETE /api/v1/events/{id}, успешный ответ без тела.
func (s *Server) handleDeleteEvent(w http.ResponseWriter, r *http.Request) {
	if err := s.app.DeleteEvent(r.Context(), r.PathValue("id")); err != nil {
		s.writeDomainError(w, "delete event", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleGetEvent — GET /api/v1/events/{id}.
func (s *Server) handleGetEvent(w http.ResponseWriter, r *http.Request) {
	event, err := s.app.GetEvent(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeDomainError(w, "get event", err)
		return
	}
	writeJSON(w, s.logger, http.StatusOK, newEventResponse(event))
}

// handleListEvents — GET /api/v1/events?user_id=&from=&to=, интервал [from, to).
func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	userID := resolveUserID(query.Get("user_id"), r)

	from, err := parseDate(query.Get("from"))
	if err != nil {
		s.writeQueryError(w, "list events", "from", err)
		return
	}
	to, err := parseDate(query.Get("to"))
	if err != nil {
		s.writeQueryError(w, "list events", "to", err)
		return
	}

	events, err := s.app.ListEvents(r.Context(), userID, from, to)
	if err != nil {
		s.writeDomainError(w, "list events", err)
		return
	}
	writeJSON(w, s.logger, http.StatusOK, newEventsResponse(events))
}

// handleListEventsByDay — GET /api/v1/events/day?user_id=&date=
// date обязателен: события суток, его содержащих.
func (s *Server) handleListEventsByDay(w http.ResponseWriter, r *http.Request) {
	s.handlePeriod(w, r, "day", s.app.ListEventsForDay)
}

// handleListEventsByWeek — GET /api/v1/events/week?user_id=&date=.
// date — любой день нужной недели (неделя начинается с понедельника).
func (s *Server) handleListEventsByWeek(w http.ResponseWriter, r *http.Request) {
	s.handlePeriod(w, r, "week", s.app.ListEventsForWeek)
}

// handleListEventsByMonth — GET /api/v1/events/month?user_id=&date=.
// date — любой день нужного месяца, допускается формат YYYY-MM.
func (s *Server) handleListEventsByMonth(w http.ResponseWriter, r *http.Request) {
	s.handlePeriod(w, r, "month", s.app.ListEventsForMonth)
}

// periodLister — метод приложения, отдающий список событий за период,
// содержащий переданную дату (день, неделя или месяц).
type periodLister func(ctx context.Context, userID string, day time.Time) ([]storage.Event, error)

// handlePeriod общая часть эндпоинтов день/неделя/месяц: разбор user_id и
// обязательного параметра date, вызов нужного метода приложения. Поведение
// совпадает с gRPC-методами ListEventsByDay/Week/Month.
func (s *Server) handlePeriod(
	w http.ResponseWriter,
	r *http.Request,
	name string,
	list periodLister,
) {
	query := r.URL.Query()
	userID := resolveUserID(query.Get("user_id"), r)

	day, err := parseDate(query.Get("date"))
	if err != nil {
		s.writeQueryError(w, "list events by "+name, "date", err)
		return
	}

	events, err := list(r.Context(), userID, day)
	if err != nil {
		s.writeDomainError(w, "list events by "+name, err)
		return
	}
	writeJSON(w, s.logger, http.StatusOK, newEventsResponse(events))
}

// bindEvent читает и разбирает тело запроса Create/Update, дополняя его
// идентификатором пользователя из заголовка. Возвращает false, если ответ
// уже отправлен.
func (s *Server) bindEvent(w http.ResponseWriter, r *http.Request, op string) (eventRequest, bool) {
	body := http.MaxBytesReader(w, r.Body, maxBodySize)
	req, err := decodeEvent(body)
	if err != nil {
		s.logger.Warn(op+" has a malformed body", "err", err)
		writeError(w, s.logger, http.StatusBadRequest, err.Error())
		return eventRequest{}, false
	}
	req.UserID = resolveUserID(req.UserID, r)
	return req, true
}

// writeQueryError логирует неверный параметр строки запроса и отвечает 400.
func (s *Server) writeQueryError(w http.ResponseWriter, op, param string, err error) {
	s.logger.Warn(op+" has an invalid parameter", "param", param, "err", err)
	writeError(w, s.logger, http.StatusBadRequest, err.Error())
}
