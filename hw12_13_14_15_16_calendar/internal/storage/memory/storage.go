package memorystorage

import (
	"context"
	"sync"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

// Storage is a thread-safe in-memory implementation of storage.Storage.
// Events live in a map keyed by ID; RWMutex allows concurrent reads
// (Get / ListByDateRange) and serializes writes (Create / Update / Delete).
type Storage struct {
	mu     sync.RWMutex
	events map[string]storage.Event
	// notifiedAt keeps the notification send time (scheduler bookkeeping;
	// it is intentionally not part of the domain storage.Event).
	notifiedAt map[string]time.Time
}

// New returns a ready-to-use in-memory storage implementation.
func New() *Storage {
	return &Storage{
		events:     make(map[string]storage.Event),
		notifiedAt: make(map[string]time.Time),
	}
}

// Create stores a new event. Returns storage.ErrAlreadyExists if an event
// with this ID already exists, and storage.ErrDateBusy if the same user
// already has an event overlapping the requested time.
func (s *Storage) Create(_ context.Context, event storage.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Duplicate ID is checked before overlaps: create must not overwrite
	// someone else's record even if the times do not conflict.
	if _, exists := s.events[event.ID]; exists {
		return storage.ErrAlreadyExists
	}
	for _, existing := range s.events {
		if existing.UserID == event.UserID && overlaps(existing, event) {
			return storage.ErrDateBusy
		}
	}
	s.events[event.ID] = event
	return nil
}

// Update replaces the stored copy of an event. Returns storage.ErrNotFound
// if the ID is unknown, and storage.ErrDateBusy if the new time overlaps
// another event of the same user.
func (s *Storage) Update(_ context.Context, event storage.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.events[event.ID]; !ok {
		return storage.ErrNotFound
	}
	for _, existing := range s.events {
		if existing.ID == event.ID {
			continue
		}
		if existing.UserID == event.UserID && overlaps(existing, event) {
			return storage.ErrDateBusy
		}
	}
	s.events[event.ID] = event
	delete(s.notifiedAt, event.ID)
	return nil
}

// Delete removes the event with the given ID. Returns storage.ErrNotFound
// if there is no such event.
func (s *Storage) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.events[id]; !ok {
		return storage.ErrNotFound
	}
	delete(s.events, id)
	delete(s.notifiedAt, id)
	return nil
}

// Get returns the event with the given ID.
func (s *Storage) Get(_ context.Context, id string) (storage.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	event, ok := s.events[id]
	if !ok {
		return storage.Event{}, storage.ErrNotFound
	}
	return event, nil
}

// ListByDateRange returns the user's events whose intervals intersect the
// window [start, end), sorted by start time.
func (s *Storage) ListByDateRange(_ context.Context, userID string, start, end time.Time) ([]storage.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]storage.Event, 0, len(s.events))
	for _, event := range s.events {
		if event.UserID != userID {
			continue
		}
		if !intersectsWindow(event, start, end) {
			continue
		}
		out = append(out, event)
	}
	sortByStart(out)
	return out, nil
}

// ListDueNotifications returns events that have notify_before set, whose
// notification moment (Start-NotifyBefore) has already arrived and that
// have not been marked as notified yet.
func (s *Storage) ListDueNotifications(_ context.Context, now time.Time) ([]storage.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]storage.Event, 0)
	for _, event := range s.events {
		if event.NotifyBefore <= 0 {
			continue
		}
		if _, done := s.notifiedAt[event.ID]; done {
			continue
		}
		if event.Start.Add(-event.NotifyBefore).After(now) {
			continue
		}
		out = append(out, event)
	}
	sortByStart(out)
	return out, nil
}

// MarkNotified marks the event as notified so it is not sent again.
// A repeated call is a no-op.
func (s *Storage) MarkNotified(_ context.Context, id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.events[id]; !ok {
		return storage.ErrNotFound
	}
	s.notifiedAt[id] = at
	return nil
}

// DeleteOlderThan removes events that started before before and returns
// the number of deleted records.
func (s *Storage) DeleteOlderThan(_ context.Context, before time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var deleted int64
	for id, event := range s.events {
		if event.Start.Before(before) {
			delete(s.events, id)
			delete(s.notifiedAt, id)
			deleted++
		}
	}
	return deleted, nil
}

// overlaps checks whether two events share at least one instant.
// Intervals are half-open: [Start, End).
func overlaps(a, b storage.Event) bool {
	return a.Start.Before(b.End()) && b.Start.Before(a.End())
}

// intersectsWindow checks whether the event interval intersects [start, end).
func intersectsWindow(e storage.Event, start, end time.Time) bool {
	return e.Start.Before(end) && start.Before(e.End())
}

// sortByStart performs an in-place insertion sort by Start.
// Selections here are small (one user's events for a period), so an
// insertion sort without extra allocations is preferred over importing "sort".
func sortByStart(events []storage.Event) {
	for i := 1; i < len(events); i++ {
		j := i
		for j > 0 && events[j].Start.Before(events[j-1].Start) {
			events[j], events[j-1] = events[j-1], events[j]
			j--
		}
	}
}
