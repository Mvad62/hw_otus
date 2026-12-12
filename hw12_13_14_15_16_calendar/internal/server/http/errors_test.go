package internalhttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

func TestHTTPStatusMapping(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"валидация", storage.ErrInvalidEvent, http.StatusBadRequest},
		{"обёрнутая валидация", fmt.Errorf("boom: %w", storage.ErrInvalidEvent), http.StatusBadRequest},
		{"нет события", storage.ErrNotFound, http.StatusNotFound},
		{"занято время", storage.ErrDateBusy, http.StatusConflict},
		{"занятый id", storage.ErrAlreadyExists, http.StatusConflict},
		{"обёрнутый занятый id", fmt.Errorf("id %q is taken: %w", "x", storage.ErrAlreadyExists), http.StatusConflict},
		{"неизвестная ошибка", errors.New("disk on fire"), http.StatusInternalServerError},
		{"nil", nil, http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := httpStatus(tc.err); got != tc.want {
				t.Fatalf("httpStatus(%v) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
}

// brokenApp — приложение, все методы которого отдают одну и ту же ошибку:
// позволяет проверить поведение сервера на сбоях, не подделывая хранилище.
type brokenApp struct{ err error }

func (f *brokenApp) CreateEvent(context.Context, storage.Event) (storage.Event, error) {
	return storage.Event{}, f.err
}

func (f *brokenApp) UpdateEvent(context.Context, storage.Event) error { return f.err }

func (f *brokenApp) DeleteEvent(context.Context, string) error { return f.err }

func (f *brokenApp) GetEvent(context.Context, string) (storage.Event, error) {
	return storage.Event{}, f.err
}

func (f *brokenApp) ListEvents(context.Context, string, time.Time, time.Time) ([]storage.Event, error) {
	return nil, f.err
}

func (f *brokenApp) ListEventsForDay(context.Context, string, time.Time) ([]storage.Event, error) {
	return nil, f.err
}

func (f *brokenApp) ListEventsForWeek(context.Context, string, time.Time) ([]storage.Event, error) {
	return nil, f.err
}

func (f *brokenApp) ListEventsForMonth(context.Context, string, time.Time) ([]storage.Event, error) {
	return nil, f.err
}

// TestInternalErrorIsNotLeaked проверяет, что текст внутренней ошибки уходит
// только в лог, а клиент получает нейтральное сообщение.
func TestInternalErrorIsNotLeaked(t *testing.T) {
	secret := errors.New("connection refused by db-01:5432")
	logg := &testLogger{}
	s := NewServer(logg, &brokenApp{err: secret}, "")

	rec := s.send(t, http.MethodGet, "/api/v1/events/1", "", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("GET = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	var payload errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if payload.Error != "internal server error" {
		t.Fatalf("error = %q, want the neutral message", payload.Error)
	}
	if !logg.has(secret.Error()) {
		t.Error("the real cause must be recorded in the log")
	}
}

// TestDomainErrorMessagesAreVisible проверяет, что ошибки клиента (4xx)
// отдаются наружу с полезным текстом.
func TestDomainErrorMessagesAreVisible(t *testing.T) {
	logg := &testLogger{}
	s := NewServer(logg, &brokenApp{err: fmt.Errorf("no such event: %w", storage.ErrNotFound)}, "")

	rec := s.send(t, http.MethodPost, "/api/v1/events",
		`{"title":"a","start":"2026-05-01T10:00:00Z","duration_seconds":1,"user_id":"u1"}`, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if msg := readError(t, rec); msg == "" {
		t.Fatal("4xx responses must carry the domain message")
	}
	if !logg.has("create event rejected") {
		t.Error("4xx must be logged with Warn")
	}
}
