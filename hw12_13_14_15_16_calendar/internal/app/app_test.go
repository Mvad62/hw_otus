package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
	memorystorage "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage/memory"
)

// memLogger — реализация Logger, собирающая записи в памяти: тестам важно
// проверять и то, что приложение ругается на невалидные запросы.
type memLogger struct {
	mu      sync.Mutex
	records []string
}

func (l *memLogger) Debug(msg string, args ...any) { l.add("debug", msg, args...) }
func (l *memLogger) Info(msg string, args ...any)  { l.add("info", msg, args...) }
func (l *memLogger) Warn(msg string, args ...any)  { l.add("warn", msg, args...) }
func (l *memLogger) Error(msg string, args ...any) { l.add("error", msg, args...) }

func (l *memLogger) add(level, msg string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, fmt.Sprintf("%s %s %v", level, msg, args))
}

// has возвращает true, если подстрока встречается в какой-нибудь записи.
func (l *memLogger) has(substr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.records {
		if strings.Contains(r, substr) {
			return true
		}
	}
	return false
}

// newTestApp — приложение поверх in-memory хранилища.
func newTestApp(t *testing.T) (*App, *memLogger) {
	t.Helper()
	logg := &memLogger{}
	return New(logg, memorystorage.New()), logg
}

func validEvent(user string, start time.Time) storage.Event {
	return storage.Event{
		Title:    "встреча",
		Start:    start,
		Duration: time.Hour,
		UserID:   user,
	}
}

func TestCreateEventGeneratesID(t *testing.T) {
	app, _ := newTestApp(t)
	ctx := context.Background()

	created, err := app.CreateEvent(ctx, validEvent("u1", utc(2026, time.May, 1, 10)))
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	if created.ID == "" {
		t.Fatal("CreateEvent must assign an id when the client did not send one")
	}

	got, err := app.GetEvent(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetEvent(%s): %v", created.ID, err)
	}
	if got.Title != "встреча" || got.UserID != "u1" {
		t.Fatalf("stored event = %+v", got)
	}
}

func TestCreateEventKeepsClientID(t *testing.T) {
	app, _ := newTestApp(t)

	created, err := app.CreateEvent(context.Background(), storage.Event{
		ID:       "client-1",
		Title:    "дело",
		Start:    utc(2026, time.May, 1, 10),
		Duration: 30 * time.Minute,
		UserID:   "u1",
	})
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	if created.ID != "client-1" {
		t.Fatalf("id = %q, want client-1", created.ID)
	}
}

func TestCreateEventRejectsTakenID(t *testing.T) {
	app, logg := newTestApp(t)
	ctx := context.Background()

	created, err := app.CreateEvent(ctx, storage.Event{
		ID:       "client-1",
		Title:    "моё",
		Start:    utc(2026, time.May, 1, 10),
		Duration: time.Hour,
		UserID:   "u1",
	})
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}

	// Тот же ID, но другое время и другой пользователь: конфликта по
	// расписанию нет, поэтому раньше событие молча перезаписывалось.
	clash := storage.Event{
		ID:       created.ID,
		Title:    "чужое",
		Start:    utc(2026, time.May, 3, 10),
		Duration: time.Hour,
		UserID:   "u2",
	}
	if _, err := app.CreateEvent(ctx, clash); !errors.Is(err, storage.ErrAlreadyExists) {
		t.Fatalf("duplicate id error = %v, want storage.ErrAlreadyExists", err)
	}
	if !logg.has("create event rejected") {
		t.Error("rejection must be logged")
	}

	got, err := app.GetEvent(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	if got.Title != "моё" || got.UserID != "u1" {
		t.Fatalf("original event was overwritten: %+v", got)
	}
}

func TestCreateEventValidation(t *testing.T) {
	tests := []struct {
		name  string
		event func() storage.Event
	}{
		{"без заголовка", func() storage.Event {
			e := validEvent("u1", utc(2026, time.May, 1, 10))
			e.Title = ""
			return e
		}},
		{"без пользователя", func() storage.Event {
			e := validEvent("u1", utc(2026, time.May, 1, 10))
			e.UserID = ""
			return e
		}},
		{"без даты", func() storage.Event {
			e := validEvent("u1", utc(2026, time.May, 1, 10))
			e.Start = time.Time{}
			return e
		}},
		{"нулевая длительность", func() storage.Event {
			e := validEvent("u1", utc(2026, time.May, 1, 10))
			e.Duration = 0
			return e
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app, logg := newTestApp(t)

			_, err := app.CreateEvent(context.Background(), tc.event())
			if !errors.Is(err, storage.ErrInvalidEvent) {
				t.Fatalf("CreateEvent error = %v, want storage.ErrInvalidEvent", err)
			}
			if !logg.has("create event rejected") {
				t.Error("rejection must be logged")
			}
		})
	}
}

func TestCreateEventDateBusy(t *testing.T) {
	app, _ := newTestApp(t)
	ctx := context.Background()

	if _, err := app.CreateEvent(ctx, validEvent("u1", utc(2026, time.May, 1, 10))); err != nil {
		t.Fatalf("first CreateEvent: %v", err)
	}

	// То же время, другой заголовок — бизнес-конфликт.
	if _, err := app.CreateEvent(ctx, validEvent("u1", utc(2026, time.May, 1, 10))); !errors.Is(err, storage.ErrDateBusy) {
		t.Fatalf("overlap error = %v, want storage.ErrDateBusy", err)
	}

	// Событие того же времени у другого пользователя не конфликтует.
	if _, err := app.CreateEvent(ctx, validEvent("u2", utc(2026, time.May, 1, 10))); err != nil {
		t.Fatalf("CreateEvent for another user: %v", err)
	}
}

func TestUpdateEventRequiresIDAndExisting(t *testing.T) {
	app, _ := newTestApp(t)
	ctx := context.Background()

	created, err := app.CreateEvent(ctx, validEvent("u1", utc(2026, time.May, 1, 10)))
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}

	if err := app.UpdateEvent(ctx, validEvent("u1", utc(2026, time.June, 1, 10))); !errors.Is(err, storage.ErrInvalidEvent) {
		t.Fatalf("update without id = %v, want storage.ErrInvalidEvent", err)
	}

	unknown := validEvent("u1", utc(2026, time.June, 1, 10))
	unknown.ID = "unknown"
	if err := app.UpdateEvent(ctx, unknown); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("update unknown = %v, want storage.ErrNotFound", err)
	}

	// Перенос собственного события не должен конфликтовать с самим собой.
	moved := created
	moved.Start = utc(2026, time.May, 1, 12)
	moved.Title = "перенесённая встреча"
	if err := app.UpdateEvent(ctx, moved); err != nil {
		t.Fatalf("UpdateEvent: %v", err)
	}
	got, err := app.GetEvent(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	if got.Title != "перенесённая встреча" || !got.Start.Equal(utc(2026, time.May, 1, 12)) {
		t.Fatalf("event after update = %+v", got)
	}
}

func TestDeleteEvent(t *testing.T) {
	app, _ := newTestApp(t)
	ctx := context.Background()

	created, err := app.CreateEvent(ctx, validEvent("u1", utc(2026, time.May, 1, 10)))
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	if err := app.DeleteEvent(ctx, created.ID); err != nil {
		t.Fatalf("DeleteEvent: %v", err)
	}
	if _, err := app.GetEvent(ctx, created.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("GetEvent after delete = %v, want storage.ErrNotFound", err)
	}
}

func TestListEventsValidatesRange(t *testing.T) {
	app, _ := newTestApp(t)
	ctx := context.Background()

	if _, err := app.ListEvents(ctx, "", utc(2026, time.May, 1, 0), utc(2026, time.May, 2, 0)); !errors.Is(err, storage.ErrInvalidEvent) {
		t.Errorf("list without user = %v, want storage.ErrInvalidEvent", err)
	}
	if _, err := app.ListEvents(ctx, "u1", utc(2026, time.May, 2, 0), utc(2026, time.May, 1, 0)); !errors.Is(err, storage.ErrInvalidEvent) {
		t.Errorf("list with end before start = %v, want storage.ErrInvalidEvent", err)
	}
}

// seedEvents наполняет хранилище событиями на разные даты одного месяца.
func seedEvents(t *testing.T, app *App, userID string) {
	t.Helper()
	ctx := context.Background()

	days := []time.Time{
		utc(2026, time.January, 1, 9),   // четверг
		utc(2026, time.January, 4, 9),   // воскресенье
		utc(2026, time.January, 5, 9),   // понедельник следующей недели
		utc(2026, time.January, 31, 23), // последний день месяца, событие переходит в февраль
	}
	for i, start := range days {
		event := validEvent(userID, start)
		event.Title = fmt.Sprintf("событие-%d", i)
		if _, err := app.CreateEvent(ctx, event); err != nil {
			t.Fatalf("seed CreateEvent: %v", err)
		}
	}
}

func TestListEventsForPeriods(t *testing.T) {
	app, _ := newTestApp(t)
	seedEvents(t, app, "u1")
	ctx := context.Background()

	tests := []struct {
		name string
		list func(userID string, day time.Time) ([]storage.Event, error)
		day  time.Time
		want []string
	}{
		{
			name: "день",
			list: func(_ string, day time.Time) ([]storage.Event, error) {
				return app.ListEventsForDay(ctx, "u1", day)
			},
			day:  utc(2026, time.January, 1, 15),
			want: []string{"событие-0"},
		},
		{
			name: "неделя с четверга по воскресенье",
			list: func(_ string, day time.Time) ([]storage.Event, error) {
				return app.ListEventsForWeek(ctx, "u1", day)
			},
			day:  utc(2026, time.January, 1, 0),
			want: []string{"событие-0", "событие-1"},
		},
		{
			name: "следующая неделя — только понедельник",
			list: func(_ string, day time.Time) ([]storage.Event, error) {
				return app.ListEventsForWeek(ctx, "u1", day)
			},
			// Неделя 05.01–12.01: событие-3 (31.01) в неё уже не попадает.
			day:  utc(2026, time.January, 5, 0),
			want: []string{"событие-2"},
		},
		{
			name: "месяц целиком",
			list: func(_ string, day time.Time) ([]storage.Event, error) {
				return app.ListEventsForMonth(ctx, "u1", day)
			},
			day:  utc(2026, time.January, 20, 0),
			want: []string{"событие-0", "событие-1", "событие-2", "событие-3"},
		},
		{
			name: "событие на стыке суток попадает в день старта",
			list: func(_ string, day time.Time) ([]storage.Event, error) {
				return app.ListEventsForDay(ctx, "u1", day)
			},
			// событие-3 занимает [31.01 23:00, 01.02 00:00).
			day:  utc(2026, time.January, 31, 0),
			want: []string{"событие-3"},
		},
		{
			name: "полуоткрытый интервал: 01.02 события уже нет",
			list: func(_ string, day time.Time) ([]storage.Event, error) {
				return app.ListEventsForDay(ctx, "u1", day)
			},
			day:  utc(2026, time.February, 1, 0),
			want: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			events, err := tc.list("u1", tc.day)
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			if len(events) != len(tc.want) {
				t.Fatalf("got %d events (%v), want %d (%v)", len(events), titles(events), len(tc.want), tc.want)
			}
			for i, want := range tc.want {
				if events[i].Title != want {
					t.Errorf("events[%d] = %q, want %q", i, events[i].Title, want)
				}
			}
		})
	}
}

func TestListEventsForPeriodRejectsEmptyUser(t *testing.T) {
	app, _ := newTestApp(t)
	ctx := context.Background()
	day := utc(2026, time.January, 1, 0)

	listers := map[string]func() error{
		"day":   func() error { _, err := app.ListEventsForDay(ctx, "", day); return err },
		"week":  func() error { _, err := app.ListEventsForWeek(ctx, "", day); return err },
		"month": func() error { _, err := app.ListEventsForMonth(ctx, "", day); return err },
	}

	for name, call := range listers {
		t.Run(name, func(t *testing.T) {
			if err := call(); !errors.Is(err, storage.ErrInvalidEvent) {
				t.Fatalf("error = %v, want storage.ErrInvalidEvent", err)
			}
		})
	}
}

func titles(events []storage.Event) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.Title)
	}
	return out
}
