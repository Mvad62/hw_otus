package memorystorage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

func newEvent(id, userID string, start time.Time, dur time.Duration) storage.Event {
	return storage.Event{
		ID:       id,
		Title:    "event-" + id,
		Start:    start,
		Duration: dur,
		UserID:   userID,
	}
}

func TestStorage_CreateGetUpdateDelete(t *testing.T) {
	ctx := context.Background()
	s := New()
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	ev := newEvent("1", "u1", base, time.Hour)
	if err := s.Create(ctx, ev); err != nil {
		t.Fatalf("Create: unexpected error: %v", err)
	}

	got, err := s.Get(ctx, "1")
	if err != nil {
		t.Fatalf("Get: unexpected error: %v", err)
	}
	if got.ID != ev.ID || got.UserID != ev.UserID || !got.Start.Equal(ev.Start) {
		t.Fatalf("Get returned mismatched event: %+v", got)
	}

	ev.Title = "renamed"
	if err := s.Update(ctx, ev); err != nil {
		t.Fatalf("Update: unexpected error: %v", err)
	}
	got, _ = s.Get(ctx, "1")
	if got.Title != "renamed" {
		t.Fatalf("Update did not persist new title, got %q", got.Title)
	}

	if err := s.Delete(ctx, "1"); err != nil {
		t.Fatalf("Delete: unexpected error: %v", err)
	}
	if _, err := s.Get(ctx, "1"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("Get after Delete: want ErrNotFound, got %v", err)
	}
}

func TestStorage_GetDelete_Unknown(t *testing.T) {
	ctx := context.Background()
	s := New()

	if _, err := s.Get(ctx, "missing"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Get: want ErrNotFound, got %v", err)
	}
	if err := s.Delete(ctx, "missing"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Delete: want ErrNotFound, got %v", err)
	}
	if err := s.Update(ctx, newEvent("missing", "u", time.Now(), time.Hour)); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Update: want ErrNotFound, got %v", err)
	}
}

func TestStorage_DateBusy_OnCreate(t *testing.T) {
	ctx := context.Background()
	s := New()
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	if err := s.Create(ctx, newEvent("a", "u1", base, time.Hour)); err != nil {
		t.Fatalf("seed Create: %v", err)
	}

	// Полное пересечение для того же пользователя -> ErrDateBusy.
	if err := s.Create(ctx, newEvent("b", "u1", base.Add(30*time.Minute), time.Hour)); !errors.Is(err, storage.ErrDateBusy) {
		t.Fatalf("overlapping Create: want ErrDateBusy, got %v", err)
	}

	// Другой пользователь может занять то же самое время.
	if err := s.Create(ctx, newEvent("c", "u2", base, time.Hour)); err != nil {
		t.Fatalf("different user Create: want ok, got %v", err)
	}

	// Стыкующиеся интервалы полуоткрыты и не должны конфликтовать.
	if err := s.Create(ctx, newEvent("d", "u1", base.Add(time.Hour), time.Hour)); err != nil {
		t.Fatalf("adjacent Create: want ok, got %v", err)
	}
}

func TestStorage_CreateRejectsDuplicateID(t *testing.T) {
	ctx := context.Background()
	s := New()
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	if err := s.Create(ctx, newEvent("dup", "u1", base, time.Hour)); err != nil {
		t.Fatalf("seed Create: %v", err)
	}

	// Другое время и другой пользователь: расписание свободно, но ID занят.
	clash := newEvent("dup", "u2", base.Add(24*time.Hour), time.Hour)
	clash.Title = "чужое"
	if err := s.Create(ctx, clash); !errors.Is(err, storage.ErrAlreadyExists) {
		t.Fatalf("duplicate id Create: want ErrAlreadyExists, got %v", err)
	}

	got, err := s.Get(ctx, "dup")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Title != "event-dup" || got.UserID != "u1" {
		t.Fatalf("original event was overwritten: %+v", got)
	}
}

func TestStorage_DateBusy_OnUpdate(t *testing.T) {
	ctx := context.Background()
	s := New()
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	if err := s.Create(ctx, newEvent("a", "u1", base, time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(ctx, newEvent("b", "u1", base.Add(2*time.Hour), time.Hour)); err != nil {
		t.Fatal(err)
	}

	// Перемещаем "b" поверх "a" -> ErrDateBusy (именно исключение самого себя
	// позволяет проходить обновлению ниже, где время не меняется).
	if err := s.Update(ctx, newEvent("b", "u1", base, time.Hour)); !errors.Is(err, storage.ErrDateBusy) {
		t.Fatalf("overlapping Update: want ErrDateBusy, got %v", err)
	}

	// Update, меняющий только title и оставляющий то же время, обязан проходить.
	if err := s.Update(ctx, storage.Event{
		ID: "a", UserID: "u1", Title: "renamed", Start: base, Duration: time.Hour,
	}); err != nil {
		t.Fatalf("no-op Update on own slot: want ok, got %v", err)
	}
}

func TestStorage_ListByDateRange(t *testing.T) {
	ctx := context.Background()
	s := New()
	base := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	// Смешиваем пользователей и интервалы.
	seed := []storage.Event{
		newEvent("1", "u1", base.Add(1*time.Hour), 30*time.Minute),
		newEvent("2", "u1", base.Add(24*time.Hour), 30*time.Minute),
		newEvent("3", "u1", base.Add(48*time.Hour), 30*time.Minute),
		newEvent("4", "u2", base.Add(1*time.Hour), 30*time.Minute),
	}
	for _, e := range seed {
		if err := s.Create(ctx, e); err != nil {
			t.Fatalf("seed Create %s: %v", e.ID, err)
		}
	}

	// Окно «сутки»: у u1 только событие "1".
	got, err := s.ListByDateRange(ctx, "u1", base, base.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("day window: want [1], got %v", ids(got))
	}

	// Окно «неделя»: отсортировано по времени начала.
	got, err = s.ListByDateRange(ctx, "u1", base, base.Add(7*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := []string{"1", "2", "3"}
	if len(got) != len(wantOrder) {
		t.Fatalf("week: want %v got %v", wantOrder, ids(got))
	}
	for i, w := range wantOrder {
		if got[i].ID != w {
			t.Fatalf("week: order mismatch at %d: want %s got %s", i, w, got[i].ID)
		}
	}

	// События другого пользователя не «протекают» в выдачу.
	got, err = s.ListByDateRange(ctx, "u2", base, base.Add(7*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "4" {
		t.Fatalf("user isolation: want [4] got %v", ids(got))
	}
}

// TestStorage_ConcurrencySafe нагружает RWMutex под detektor гонок.
// Запускать через `go test -race`.
func TestStorage_ConcurrencySafe(t *testing.T) {
	ctx := context.Background()
	s := New()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	const n = 200
	var wg sync.WaitGroup

	// Писатели: у каждого свой пользователь и свой слот, бизнес-конфликтов нет.
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			ev := newEvent(fmt.Sprintf("w-%d", i), fmt.Sprintf("user-%d", i), base.Add(time.Duration(i)*time.Hour), 30*time.Minute)
			if err := s.Create(ctx, ev); err != nil {
				t.Errorf("concurrent Create: %v", err)
			}
		}(i)
	}

	// Читатели: параллельно долбят Get / List во время записей.
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _ = s.Get(ctx, "w-1")
		}()
		go func() {
			defer wg.Done()
			_, _ = s.ListByDateRange(ctx, "user-1", base, base.Add(24*time.Hour))
		}()
	}

	wg.Wait()

	all, err := s.ListByDateRange(ctx, "user-1", base.Add(-time.Hour), base.Add(1000*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 {
		t.Fatalf("want 1 event for user-1, got %d", len(all))
	}
}

func TestStorage_ConcurrentCreateOneSlot(t *testing.T) {
	ctx := context.Background()
	s := New()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	const n = 50
	results := make(chan error, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			results <- s.Create(ctx, newEvent(fmt.Sprintf("slot-%d", i), "u1", base, time.Hour))
		}(i)
	}
	wg.Wait()
	close(results)

	successes := 0
	for err := range results {
		if err == nil {
			successes++
			continue
		}
		if !errors.Is(err, storage.ErrDateBusy) {
			t.Fatalf("unexpected concurrent Create error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("want exactly 1 successful Create, got %d", successes)
	}
}

func ids(events []storage.Event) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.ID)
	}
	return out
}

func TestStorage_ListDueNotifications(t *testing.T) {
	ctx := context.Background()
	s := New()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	// Due: notify moment (start - notify_before) has arrived.
	due := newEvent("due", "u1", now.Add(30*time.Minute), time.Hour)
	due.NotifyBefore = time.Hour
	// Not due: notify moment is still in the future.
	future := newEvent("future", "u1", now.Add(3*time.Hour), time.Hour)
	future.NotifyBefore = time.Hour
	// No notification configured (start later to avoid overlap with due).
	plain := newEvent("plain", "u1", now.Add(5*time.Hour), time.Hour)
	// NotifyBefore == 0 is treated as "absent".
	zero := newEvent("zero", "u1", now.Add(7*time.Hour), time.Hour)
	zero.NotifyBefore = 0

	for _, ev := range []storage.Event{due, future, plain, zero} {
		if err := s.Create(ctx, ev); err != nil {
			t.Fatalf("Create(%s): %v", ev.ID, err)
		}
	}

	got, err := s.ListDueNotifications(ctx, now)
	if err != nil {
		t.Fatalf("ListDueNotifications: %v", err)
	}
	if want := "due"; strings.Join(ids(got), ",") != want {
		t.Fatalf("due events = %v, want %q", ids(got), want)
	}

	if err := s.MarkNotified(ctx, "due", now); err != nil {
		t.Fatalf("MarkNotified: %v", err)
	}
	got, err = s.ListDueNotifications(ctx, now)
	if err != nil {
		t.Fatalf("ListDueNotifications after mark: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("after MarkNotified want empty, got %v", ids(got))
	}
}

func TestStorage_UpdateResetsNotifiedAt(t *testing.T) {
	ctx := context.Background()
	s := New()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	event := newEvent("updated", "u1", now.Add(30*time.Minute), time.Hour)
	event.NotifyBefore = time.Hour
	if err := s.Create(ctx, event); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.MarkNotified(ctx, event.ID, now); err != nil {
		t.Fatalf("MarkNotified: %v", err)
	}

	event.Title = "updated title"
	if err := s.Update(ctx, event); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := s.ListDueNotifications(ctx, now)
	if err != nil {
		t.Fatalf("ListDueNotifications: %v", err)
	}
	if want := "updated"; strings.Join(ids(got), ",") != want {
		t.Fatalf("due events after Update = %v, want %q", ids(got), want)
	}
}

func TestStorage_MarkNotified_Unknown(t *testing.T) {
	s := New()
	if err := s.MarkNotified(context.Background(), "missing", time.Now()); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("MarkNotified unknown: want ErrNotFound, got %v", err)
	}
}

func TestStorage_DeleteOlderThan(t *testing.T) {
	ctx := context.Background()
	s := New()
	cutoff := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)

	old := newEvent("old", "u1", cutoff.Add(-time.Hour), time.Hour)
	old.NotifyBefore = time.Hour
	boundary := newEvent("boundary", "u1", cutoff, time.Hour)
	fresh := newEvent("fresh", "u1", cutoff.Add(time.Hour), time.Hour)

	for _, ev := range []storage.Event{old, boundary, fresh} {
		if err := s.Create(ctx, ev); err != nil {
			t.Fatalf("Create(%s): %v", ev.ID, err)
		}
	}

	deleted, err := s.DeleteOlderThan(ctx, cutoff)
	if err != nil {
		t.Fatalf("DeleteOlderThan: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}
	if _, err := s.Get(ctx, "old"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("old event should be gone, got %v", err)
	}
	if _, err := s.Get(ctx, "boundary"); err != nil {
		t.Fatalf("boundary event should remain: %v", err)
	}
	if _, err := s.Get(ctx, "fresh"); err != nil {
		t.Fatalf("fresh event should remain: %v", err)
	}

	// Marked notification for a deleted event must not resurrect the mark.
	if err := s.MarkNotified(ctx, "fresh", time.Now()); err != nil {
		t.Fatalf("MarkNotified: %v", err)
	}
	if _, err := s.DeleteOlderThan(ctx, cutoff.Add(2*time.Hour)); err != nil {
		t.Fatalf("DeleteOlderThan: %v", err)
	}
	got, err := s.ListDueNotifications(ctx, time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatalf("ListDueNotifications: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("after full cleanup want empty, got %v", ids(got))
	}
}
