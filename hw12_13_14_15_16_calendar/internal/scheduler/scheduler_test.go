package scheduler

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/queue"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
	memorystorage "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage/memory"
)

type nopLogger struct{}

func (nopLogger) Info(string, ...any)  {}
func (nopLogger) Error(string, ...any) {}

// fakePublisher records published bodies and can be told to fail.
type fakePublisher struct {
	mu     sync.Mutex
	bodies [][]byte
	fail   bool
	closed bool
}

func (p *fakePublisher) Publish(_ context.Context, body []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fail {
		return errors.New("publish failed")
	}
	p.bodies = append(p.bodies, body)
	return nil
}

func (p *fakePublisher) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	return nil
}

func (p *fakePublisher) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.bodies)
}

func TestTick_PublishesDueNotificationsOnce(t *testing.T) {
	ctx := context.Background()
	store := memorystorage.New()
	pub := &fakePublisher{}
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	due := storage.Event{
		ID: "due", Title: "meet", UserID: "u1",
		Start:        now.Add(30 * time.Minute),
		Duration:     time.Hour,
		NotifyBefore: time.Hour,
	}
	if err := store.Create(ctx, due); err != nil {
		t.Fatalf("Create: %v", err)
	}

	s := New(store, pub, nopLogger{}, Config{})
	s.now = func() time.Time { return now }

	if err := s.Tick(ctx); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if pub.count() != 1 {
		t.Fatalf("published %d messages, want 1", pub.count())
	}

	// Second tick must not re-publish: the event is marked notified.
	if err := s.Tick(ctx); err != nil {
		t.Fatalf("Tick #2: %v", err)
	}
	if pub.count() != 1 {
		t.Fatalf("after second tick published %d, want 1", pub.count())
	}

	n, err := queue.Decode(pub.bodies[0])
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if n.EventID != "due" || n.UserID != "u1" || n.Title != "meet" {
		t.Fatalf("unexpected notification: %+v", n)
	}
}

func TestTick_PublishFailureRetries(t *testing.T) {
	ctx := context.Background()
	store := memorystorage.New()
	pub := &fakePublisher{fail: true}
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	due := storage.Event{
		ID: "retry", Title: "t", UserID: "u1",
		Start: now.Add(-time.Minute), Duration: time.Hour, NotifyBefore: time.Hour,
	}
	if err := store.Create(ctx, due); err != nil {
		t.Fatalf("Create: %v", err)
	}

	s := New(store, pub, nopLogger{}, Config{})
	s.now = func() time.Time { return now }

	if err := s.Tick(ctx); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if pub.count() != 0 {
		t.Fatalf("failed publish should not record, got %d", pub.count())
	}

	pub.fail = false
	if err := s.Tick(ctx); err != nil {
		t.Fatalf("Tick retry: %v", err)
	}
	if pub.count() != 1 {
		t.Fatalf("retry published %d, want 1", pub.count())
	}
}

func TestTick_DeletesOldEvents(t *testing.T) {
	ctx := context.Background()
	store := memorystorage.New()
	pub := &fakePublisher{}
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	old := storage.Event{
		ID: "old", Title: "past", UserID: "u1",
		Start: now.AddDate(-2, 0, 0), Duration: time.Hour,
	}
	fresh := storage.Event{
		ID: "fresh", Title: "now", UserID: "u1",
		Start: now.Add(time.Hour), Duration: time.Hour,
	}
	for _, ev := range []storage.Event{old, fresh} {
		if err := store.Create(ctx, ev); err != nil {
			t.Fatalf("Create(%s): %v", ev.ID, err)
		}
	}

	s := New(store, pub, nopLogger{}, Config{})
	s.now = func() time.Time { return now }

	if err := s.Tick(ctx); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if _, err := store.Get(ctx, "old"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("old event should be deleted, got %v", err)
	}
	if _, err := store.Get(ctx, "fresh"); err != nil {
		t.Fatalf("fresh event should remain: %v", err)
	}
}
