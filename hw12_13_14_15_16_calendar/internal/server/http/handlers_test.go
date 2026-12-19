package internalhttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/app"
	memorystorage "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage/memory"
)

// testLogger — логгер, собирающий записи в памяти: тестам важно проверять и
// побочные эффекты (логирование запросов и отказов), а не только ответы.
type testLogger struct {
	mu      sync.Mutex
	records []string
}

func (l *testLogger) Debug(msg string, args ...any) { l.add("debug", msg, args...) }
func (l *testLogger) Info(msg string, args ...any)  { l.add("info", msg, args...) }
func (l *testLogger) Warn(msg string, args ...any)  { l.add("warn", msg, args...) }
func (l *testLogger) Error(msg string, args ...any) { l.add("error", msg, args...) }

func (l *testLogger) add(level, msg string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, fmt.Sprintf("%s %s %v", level, msg, args))
}

// has возвращает true, если подстрока встречается хотя бы в одной записи.
func (l *testLogger) has(substr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, rec := range l.records {
		if strings.Contains(rec, substr) {
			return true
		}
	}
	return false
}

// newTestServer — сервер с настоящим приложением поверх in-memory хранилища:
// проверяется связка transport -> app -> storage, а не заглушка.
func newTestServer(t *testing.T) (*Server, *testLogger) {
	t.Helper()

	logg := &testLogger{}
	return NewServer(logg, app.New(logg, memorystorage.New()), ""), logg
}

// send отправляет запрос к роутеру сервера. body пустой строкой означает отсутствие тела.
func (s *Server) send(t *testing.T, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}

	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	return rec
}

// eventBody — тело запроса Create/Update в том формате, который ожидает API.
func eventBody(userID, title, start string, durationSeconds float64) string {
	return fmt.Sprintf(
		`{"title":%q,"description":"описание","start":%q,"duration_seconds":%g,"user_id":%q}`,
		title, start, durationSeconds, userID,
	)
}

// readError читает тело ответа как errorResponse.
func readError(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()

	var payload errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	return payload.Error
}

// readEvent читает тело ответа как DTO одного события.
func readEvent(t *testing.T, rec *httptest.ResponseRecorder) eventResponse {
	t.Helper()

	var payload eventResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode event body %q: %v", rec.Body.String(), err)
	}
	return payload
}

// readList читает тело ответа как списочный DTO.
func readList(t *testing.T, rec *httptest.ResponseRecorder) eventsResponse {
	t.Helper()

	var payload eventsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode list body %q: %v", rec.Body.String(), err)
	}
	return payload
}

// createEvent создаёт событие и возвращает его DTO; тесты CRUD начинаются именно так.
func createEvent(t *testing.T, s *Server, userID, title, start string, duration time.Duration) eventResponse {
	t.Helper()

	rec := s.send(t, http.MethodPost, "/api/v1/events", eventBody(userID, title, start, duration.Seconds()), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/events = %d (%s), want %d",
			rec.Code, rec.Body.String(), http.StatusCreated)
	}
	return readEvent(t, rec)
}

func TestCreateGetUpdateDeleteLifecycle(t *testing.T) {
	s, _ := newTestServer(t)

	created := createEvent(t, s, "u1", "встреча", "2026-05-01T10:00:00Z", time.Hour)
	if created.ID == "" {
		t.Fatal("create must return the generated id")
	}
	if created.DurationSeconds != 3600 || !created.End.Equal(created.Start.Add(time.Hour)) {
		t.Fatalf("unexpected DTO: %+v", created)
	}

	rec := s.send(t, http.MethodGet, "/api/v1/events/"+created.ID, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET event = %d (%s), want %d", rec.Code, rec.Body.String(), http.StatusOK)
	}
	if got := readEvent(t, rec); got.Title != "встреча" || got.UserID != "u1" {
		t.Fatalf("GET event = %+v", got)
	}

	rec = s.send(t, http.MethodPut, "/api/v1/events/"+created.ID, "",
		map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT with empty body = %d, want %d", rec.Code, http.StatusBadRequest)
	}

	rec = s.send(t, http.MethodPut, "/api/v1/events/"+created.ID,
		eventBody("u1", "перенесённая", "2026-05-01T12:00:00Z", 1800), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT event = %d (%s), want %d", rec.Code, rec.Body.String(), http.StatusOK)
	}
	if got := readEvent(t, rec); got.Title != "перенесённая" || got.DurationSeconds != 1800 {
		t.Fatalf("PUT response = %+v", got)
	}

	rec = s.send(t, http.MethodDelete, "/api/v1/events/"+created.ID, "", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE event = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("DELETE must have an empty body, got %q", rec.Body.String())
	}

	rec = s.send(t, http.MethodGet, "/api/v1/events/"+created.ID, "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET after delete = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestCreateEventFromHeaderUser(t *testing.T) {
	s, _ := newTestServer(t)

	// user_id в теле отсутствует — сервер берёт его из заголовка X-User-Id.
	body := `{"title":"по заголовку","start":"2026-05-02T09:00:00Z","duration_seconds":900}`
	rec := s.send(t, http.MethodPost, "/api/v1/events", body, map[string]string{headerUserID: "header-user"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST = %d (%s), want %d", rec.Code, rec.Body.String(), http.StatusCreated)
	}
	if got := readEvent(t, rec); got.UserID != "header-user" {
		t.Fatalf("user_id = %q, want header-user", got.UserID)
	}
}

// TestCreateEventDuplicateID проверяет, что занятый id даёт 409 и не
// перезаписывает чужое событие.
func TestCreateEventDuplicateID(t *testing.T) {
	s, _ := newTestServer(t)

	first := s.send(t, http.MethodPost, "/api/v1/events",
		`{"id":"fixed-id","title":"моё","start":"2026-05-01T10:00:00Z","duration_seconds":3600,"user_id":"u1"}`, nil)
	if first.Code != http.StatusCreated {
		t.Fatalf("POST = %d (%s), want %d", first.Code, first.Body.String(), http.StatusCreated)
	}
	if got := readEvent(t, first); got.ID != "fixed-id" {
		t.Fatalf("id = %q, want fixed-id", got.ID)
	}

	// Другой пользователь и другое время: конфликта по расписанию нет.
	rec := s.send(t, http.MethodPost, "/api/v1/events",
		`{"id":"fixed-id","title":"чужое","start":"2026-05-03T10:00:00Z","duration_seconds":3600,"user_id":"u2"}`, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate id POST = %d (%s), want %d", rec.Code, rec.Body.String(), http.StatusConflict)
	}
	if msg := readError(t, rec); !strings.Contains(msg, "already exists") {
		t.Fatalf("error = %q, want the already exists message", msg)
	}

	if got := readEvent(t, s.send(t, http.MethodGet, "/api/v1/events/fixed-id", "", nil)); got.Title != "моё" || got.UserID != "u1" {
		t.Fatalf("original event was overwritten: %+v", got)
	}
}

func TestCreateEventValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"не JSON", `not-json`, "decode request body"},
		{"неизвестное поле", `{"title":"a","start":"2026-05-01T10:00:00Z","duration_seconds":1,"user_id":"u","extra":1}`, "unknown field"},
		{"два объекта подряд", `{"title":"a"} {"title":"b"}`, "single JSON object"},
		{"трейлинг после объекта", `{"title":"a","start":"2026-05-01T10:00:00Z","duration_seconds":1,"user_id":"u"} garbage`, "trailing request body"},
		{"без заголовка", `{"start":"2026-05-01T10:00:00Z","duration_seconds":1,"user_id":"u1"}`, "title is required"},
		{"без пользователя", `{"title":"a","start":"2026-05-01T10:00:00Z","duration_seconds":1}`, "user_id is required"},
		{"без даты", `{"title":"a","duration_seconds":1,"user_id":"u1"}`, "start is required"},
		{"нулевая длительность", `{"title":"a","start":"2026-05-01T10:00:00Z","duration_seconds":0,"user_id":"u1"}`, "duration must be greater than zero"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, logg := newTestServer(t)

			rec := s.send(t, http.MethodPost, "/api/v1/events", tc.body, nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("POST = %d (%s), want %d", rec.Code, rec.Body.String(), http.StatusBadRequest)
			}
			if msg := readError(t, rec); !strings.Contains(msg, tc.want) {
				t.Fatalf("error = %q, want it to contain %q", msg, tc.want)
			}
			if !logg.has("http_request") {
				t.Error("every request must be logged by middleware")
			}
		})
	}
}

func TestCreateEventConflict(t *testing.T) {
	s, logg := newTestServer(t)

	created := createEvent(t, s, "u1", "первое", "2026-05-01T10:00:00Z", time.Hour)

	rec := s.send(t, http.MethodPost, "/api/v1/events",
		eventBody("u1", "второе", "2026-05-01T10:30:00Z", 600), nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("overlapping POST = %d, want %d", rec.Code, http.StatusConflict)
	}
	if !logg.has("rejected") {
		t.Error("domain rejections must be logged with Warn")
	}

	// Другой пользователь на то же время не конфликтует.
	if other := createEvent(t, s, "u2", "чужое", "2026-05-01T10:30:00Z", 600); other.ID == "" {
		t.Fatal("event for another user must be created")
	}
	if again := readEvent(t, s.send(t, http.MethodGet, "/api/v1/events/"+created.ID, "", nil)); again.Title != "первое" {
		t.Fatalf("first event changed: %+v", again)
	}
}

func TestUpdateEventIDMismatch(t *testing.T) {
	s, _ := newTestServer(t)

	created := createEvent(t, s, "u1", "встреча", "2026-05-01T10:00:00Z", time.Hour)

	body := `{"id":"другой","title":"a","start":"2026-05-02T10:00:00Z","duration_seconds":60,"user_id":"u1"}`
	rec := s.send(t, http.MethodPut, "/api/v1/events/"+created.ID, body, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT with mismatched id = %d (%s), want %d",
			rec.Code, rec.Body.String(), http.StatusBadRequest)
	}
	if msg := readError(t, rec); !strings.Contains(msg, "must match") {
		t.Fatalf("error = %q", msg)
	}
}

func TestGetEventUnknownID(t *testing.T) {
	s, logg := newTestServer(t)

	rec := s.send(t, http.MethodGet, "/api/v1/events/unknown", "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET unknown = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if !logg.has("get event rejected") {
		t.Error("404 must be logged as a warning")
	}
}

// seedRange создаёт события пользователя в указанном окне для списочных тестов.
func seedRange(t *testing.T, s *Server, userID string) {
	t.Helper()

	starts := []string{"2026-01-01T09:00:00Z", "2026-01-04T09:00:00Z", "2026-01-05T09:00:00Z", "2026-01-31T23:00:00Z"}
	for i, start := range starts {
		createEvent(t, s, userID, fmt.Sprintf("событие-%d", i), start, time.Hour)
	}
}

func TestListEvents(t *testing.T) {
	s, _ := newTestServer(t)
	seedRange(t, s, "u1")

	tests := []struct {
		name   string
		target string
		want   []string
	}{
		{
			name:   "неделя интервалом",
			target: "/api/v1/events?user_id=u1&from=2026-01-01T00:00:00Z&to=2026-01-05T00:00:00Z",
			want:   []string{"событие-0", "событие-1"},
		},
		{
			name:   "день",
			target: "/api/v1/events/day?user_id=u1&date=2026-01-01",
			want:   []string{"событие-0"},
		},
		{
			name:   "неделя по понедельникам",
			target: "/api/v1/events/week?user_id=u1&date=2026-01-02",
			want:   []string{"событие-0", "событие-1"},
		},
		{
			name:   "месяц по формату YYYY-MM",
			target: "/api/v1/events/month?user_id=u1&date=2026-01",
			want:   []string{"событие-0", "событие-1", "событие-2", "событие-3"},
		},
		{
			name:   "месяц без событий",
			target: "/api/v1/events/month?user_id=u1&date=2026-03",
			want:   nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := s.send(t, http.MethodGet, tc.target, "", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s = %d (%s), want %d", tc.target, rec.Code, rec.Body.String(), http.StatusOK)
			}

			payload := readList(t, rec)
			if payload.Count != len(tc.want) || len(payload.Events) != len(tc.want) {
				t.Fatalf("got %d events %v, want %d %v", payload.Count, listTitles(payload), len(tc.want), tc.want)
			}
			for i, want := range tc.want {
				if payload.Events[i].Title != want {
					t.Errorf("events[%d] = %q, want %q", i, payload.Events[i].Title, want)
				}
			}
			if payload.Events == nil {
				t.Error("events must serialize as [] rather than null")
			}
		})
	}
}

func TestListEventsUserFromHeader(t *testing.T) {
	s, _ := newTestServer(t)
	seedRange(t, s, "header-user")

	rec := s.send(t, http.MethodGet, "/api/v1/events/day?date=2026-01-01", "",
		map[string]string{headerUserID: "header-user"})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d (%s), want %d", rec.Code, rec.Body.String(), http.StatusOK)
	}
	if got := readList(t, rec); got.Count != 1 {
		t.Fatalf("count = %d, want 1", got.Count)
	}
}

func TestListEventsBadRequests(t *testing.T) {
	s, _ := newTestServer(t)
	seedRange(t, s, "u1")

	tests := []struct {
		name   string
		target string
		want   string
	}{
		{"без пользователя", "/api/v1/events/day?date=2026-01-01", "user_id is required"},
		{"без даты", "/api/v1/events/day?user_id=u1", "date is required"},
		{"битая дата", "/api/v1/events/month?user_id=u1&date=01.2026", "invalid date"},
		{"to раньше from", "/api/v1/events?user_id=u1&from=2026-01-05T00:00:00Z&to=2026-01-01T00:00:00Z",
			"end must be after start"},
		{"битый from", "/api/v1/events?user_id=u1&from=yesterday&to=2026-01-05T00:00:00Z", "invalid date"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := s.send(t, http.MethodGet, tc.target, "", nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("GET %s = %d (%s), want %d", tc.target, rec.Code, rec.Body.String(), http.StatusBadRequest)
			}
			if msg := readError(t, rec); !strings.Contains(msg, tc.want) {
				t.Fatalf("error = %q, want it to contain %q", msg, tc.want)
			}
		})
	}
}

func TestRoutingAndLegacyEndpoints(t *testing.T) {
	s, _ := newTestServer(t)

	tests := []struct {
		name   string
		method string
		target string
		code   int
		body   string
	}{
		{"hello", http.MethodGet, "/hello", http.StatusOK, "Hello, world!\n"},
		{"корень", http.MethodGet, "/", http.StatusOK, "calendar\n"},
		{"несуществующий путь", http.MethodGet, "/nope", http.StatusNotFound, ""},
		{"неверный метод", http.MethodPost, "/api/v1/events/1", http.StatusMethodNotAllowed, ""},
		{"неверный метод для коллекций", http.MethodDelete, "/api/v1/events", http.StatusMethodNotAllowed, ""},
		{"неверный метод для периода", http.MethodPost, "/api/v1/events/day", http.StatusMethodNotAllowed, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := s.send(t, tc.method, tc.target, "", nil)
			if rec.Code != tc.code {
				t.Fatalf("%s %s = %d, want %d", tc.method, tc.target, rec.Code, tc.code)
			}
			if tc.body != "" && rec.Body.String() != tc.body {
				t.Fatalf("body = %q, want %q", rec.Body.String(), tc.body)
			}
		})
	}
}

// TestMethodNotAllowedSendsAllow проверяет, что неверный метод известного пути
// отдаёт 405 и подсказывает допустимые методы заголовком Allow.
func TestMethodNotAllowedSendsAllow(t *testing.T) {
	s, logg := newTestServer(t)

	rec := s.send(t, http.MethodPatch, "/api/v1/events/1", "", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("PATCH = %d (%s), want %d", rec.Code, rec.Body.String(), http.StatusMethodNotAllowed)
	}
	if got := rec.Header().Get("Allow"); got != "GET, PUT, DELETE" {
		t.Fatalf("Allow = %q, want %q", got, "GET, PUT, DELETE")
	}
	if !logg.has("method not allowed") {
		t.Error("405 must be logged")
	}
}

func TestRequestBodySizeLimit(t *testing.T) {
	s, _ := newTestServer(t)

	huge := `{"title":"` + strings.Repeat("x", maxBodySize+1) +
		`","start":"2026-05-01T10:00:00Z","duration_seconds":1,"user_id":"u1"}`
	rec := s.send(t, http.MethodPost, "/api/v1/events", huge, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized body = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

// listTitles — заголовки событий списочного ответа, для сообщений об ошибках.
func listTitles(payload eventsResponse) []string {
	out := make([]string, 0, len(payload.Events))
	for _, e := range payload.Events {
		out = append(out, e.Title)
	}
	return out
}
