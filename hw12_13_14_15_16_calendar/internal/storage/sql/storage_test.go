package sqlstorage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

func testStorage(t *testing.T) *Storage {
	t.Helper()

	dsn := os.Getenv("CALENDAR_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("CALENDAR_TEST_POSTGRES_DSN is not set")
	}

	s := New(dsn)
	if err := s.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() {
		_ = s.Close(context.Background())
	})
	return s
}

func TestStorage_CreateConcurrentSlot(t *testing.T) {
	s := testStorage(t)
	ctx := context.Background()
	userID := fmt.Sprintf("sql-concurrent-%d", time.Now().UnixNano())
	base := time.Now().UTC().Add(time.Hour).Truncate(time.Second)

	t.Cleanup(func() {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM events WHERE user_id = $1`, userID)
	})

	const workers = 20
	results := make(chan error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			results <- s.Create(ctx, storage.Event{
				ID:       fmt.Sprintf("%s-%d", userID, i),
				Title:    "concurrent",
				Start:    base,
				Duration: time.Hour,
				UserID:   userID,
			})
		}(i)
	}
	wg.Wait()
	close(results)

	successes := 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, storage.ErrDateBusy):
		default:
			t.Fatalf("unexpected Create error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("want exactly 1 successful Create, got %d", successes)
	}
}

func TestStorage_CreateRejectsDuplicateID(t *testing.T) {
	s := testStorage(t)
	ctx := context.Background()
	userID := fmt.Sprintf("sql-dup-%d", time.Now().UnixNano())
	otherUserID := userID + "-other"

	t.Cleanup(func() {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM events WHERE user_id IN ($1, $2)`, userID, otherUserID)
	})

	event := storage.Event{
		ID:       fmt.Sprintf("%s-event", userID),
		Title:    "первое",
		Start:    time.Now().UTC().Add(time.Hour).Truncate(time.Second),
		Duration: time.Hour,
		UserID:   userID,
	}
	if err := s.Create(ctx, event); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Другой пользователь и другое время: PRIMARY KEY должен дать
	// storage.ErrAlreadyExists, а не сырую ошибку БД.
	clash := event
	clash.UserID = otherUserID
	clash.Title = "чужое"
	if err := s.Create(ctx, clash); !errors.Is(err, storage.ErrAlreadyExists) {
		t.Fatalf("duplicate id Create: want ErrAlreadyExists, got %v", err)
	}
}

func TestStorage_FractionalDuration(t *testing.T) {
	s := testStorage(t)
	ctx := context.Background()
	userID := fmt.Sprintf("sql-fraction-%d", time.Now().UnixNano())
	event := storage.Event{
		ID:       fmt.Sprintf("%s-event", userID),
		Title:    "fractional",
		Start:    time.Now().UTC().Add(2 * time.Hour).Truncate(time.Second),
		Duration: 1500 * time.Millisecond,
		UserID:   userID,
	}

	t.Cleanup(func() {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM events WHERE user_id = $1`, userID)
	})

	if err := s.Create(ctx, event); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := s.Get(ctx, event.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Duration != event.Duration {
		t.Fatalf("Duration = %v, want %v", got.Duration, event.Duration)
	}
}

func TestStorage_UpdateResetsNotifiedAt(t *testing.T) {
	s := testStorage(t)
	ctx := context.Background()
	userID := fmt.Sprintf("sql-update-notified-%d", time.Now().UnixNano())
	now := time.Now().UTC().Truncate(time.Second)
	event := storage.Event{
		ID:           fmt.Sprintf("%s-event", userID),
		Title:        "before",
		Start:        now.Add(30 * time.Minute),
		Duration:     time.Hour,
		UserID:       userID,
		NotifyBefore: time.Hour,
	}

	t.Cleanup(func() {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM events WHERE user_id = $1`, userID)
	})

	if err := s.Create(ctx, event); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.MarkNotified(ctx, event.ID, now); err != nil {
		t.Fatalf("MarkNotified: %v", err)
	}

	event.Title = "after"
	if err := s.Update(ctx, event); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := s.ListDueNotifications(ctx, now)
	if err != nil {
		t.Fatalf("ListDueNotifications: %v", err)
	}
	for _, item := range got {
		if item.ID == event.ID {
			return
		}
	}
	t.Fatalf("updated event %q should be due for notification, got %v", event.ID, got)
}
