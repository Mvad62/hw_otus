package internalhttp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

// maxBodySize — ограничение на размер тела запроса: API не должен
// превращаться в бесплатный файловый хост.
const maxBodySize = 1 << 20 // 1 МиБ

// dateLayout — формат даты в параметрах строки запроса для эндпоинтов
// день/неделя/месяц.
const dateLayout = "2006-01-02"

// monthLayout — сокращённый формат «год-месяц», удобочитаемый для /month.
const monthLayout = "2006-01"

// eventRequest — тело запросов Create и Update.
//
// Start принимает формат RFC3339 (разбор делает encoding/json), длительности
// передаются в секундах: JSON не имеет нативного типа для time.Duration.
type eventRequest struct {
	ID                  string    `json:"id"`
	Title               string    `json:"title"`
	Description         string    `json:"description"`
	Start               time.Time `json:"start"`
	DurationSeconds     float64   `json:"duration_seconds"`
	UserID              string    `json:"user_id"`
	NotifyBeforeSeconds float64   `json:"notify_before_seconds"`
}

// toDomain переводит DTO к доменной сущности. Пустой user_id в теле допустим:
// он может прийти заголовком X-User-Id (см. resolveUserID).
func (r eventRequest) toDomain() storage.Event {
	return storage.Event{
		ID:           r.ID,
		Title:        r.Title,
		Description:  r.Description,
		Start:        r.Start.UTC(),
		Duration:     time.Duration(r.DurationSeconds * float64(time.Second)),
		UserID:       r.UserID,
		NotifyBefore: time.Duration(r.NotifyBeforeSeconds * float64(time.Second)),
	}
}

// eventResponse — DTO одного события в ответах.
type eventResponse struct {
	ID                  string    `json:"id"`
	Title               string    `json:"title"`
	Description         string    `json:"description,omitempty"`
	Start               time.Time `json:"start"`
	DurationSeconds     float64   `json:"duration_seconds"`
	End                 time.Time `json:"end"`
	UserID              string    `json:"user_id"`
	NotifyBeforeSeconds float64   `json:"notify_before_seconds"`
}

// newEventResponse строит DTO из доменной сущности.
func newEventResponse(event storage.Event) eventResponse {
	return eventResponse{
		ID:                  event.ID,
		Title:               event.Title,
		Description:         event.Description,
		Start:               event.Start.UTC(),
		DurationSeconds:     event.Duration.Seconds(),
		End:                 event.End().UTC(),
		UserID:              event.UserID,
		NotifyBeforeSeconds: event.NotifyBefore.Seconds(),
	}
}

// eventsResponse — ответ списочных эндпоинтов.
type eventsResponse struct {
	Count  int             `json:"count"`
	Events []eventResponse `json:"events"`
}

// newEventsResponse строит списочный ответ; nil превращаем в пустой массив,
// чтобы клиенту не приходилось проверять null.
func newEventsResponse(events []storage.Event) eventsResponse {
	items := make([]eventResponse, 0, len(events))
	for _, e := range events {
		items = append(items, newEventResponse(e))
	}
	return eventsResponse{Count: len(items), Events: items}
}

// errorResponse — единый формат ошибки HTTP API.
type errorResponse struct {
	Error string `json:"error"`
}

// decodeEvent разбирает тело запросов Create и Update. Возвращает ошибку, если
// тело не является одним JSON-объектом из известных полей.
func decodeEvent(body io.Reader) (eventRequest, error) {
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()

	var req eventRequest
	if err := dec.Decode(&req); err != nil {
		return eventRequest{}, fmt.Errorf("decode request body: %w", err)
	}
	// Второй Decode должен встретить EOF: после объекта не должно быть ни
	// второго объекта, ни другого символического trailing-контента.
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		if err == nil {
			return eventRequest{}, fmt.Errorf("request body must contain a single JSON object")
		}
		return eventRequest{}, fmt.Errorf("decode trailing request body: %w", err)
	}
	return req, nil
}

// writeJSON пишет ответ в формате JSON с указанным статусом.
func writeJSON(w http.ResponseWriter, logger Logger, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(payload); err != nil {
		logger.Error("write json response failed", "err", err)
	}
}

// writeError пишет однотипный JSON-ответ с описанием ошибки.
func writeError(w http.ResponseWriter, logger Logger, status int, message string) {
	writeJSON(w, logger, status, errorResponse{Error: message})
}

// parseDate разбирает дату из параметра строки запроса: сначала RFC3339,
// затем "YYYY-MM-DD", затем "YYYY-MM". Результат всегда в UTC.
func parseDate(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, fmt.Errorf("date is required")
	}
	for _, layout := range []string{time.RFC3339, dateLayout, monthLayout} {
		if t, err := time.Parse(layout, value); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date %q: want RFC3339, YYYY-MM-DD or YYYY-MM", value)
}

// resolveUserID возвращает идентификатор пользователя: сначала явное значение
// из тела или параметра, затем заголовок X-User-Id — по ТЗ ID пользователя
// может передаваться и так, и так.
func resolveUserID(value string, r *http.Request) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return r.Header.Get(headerUserID)
}
