package memorystorage

import (
	"context"
	"sync"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

// Storage — потокобезопасная in-memory реализация storage.Storage.
// События лежат в map по ключу ID; RWMutex разрешает параллельные чтения
// (Get / ListByDateRange) и сериализует записи (Create / Update / Delete).
type Storage struct {
	mu     sync.RWMutex
	events map[string]storage.Event
}

// New возвращает готовую к использованию in-memory реализацию хранилища.
func New() *Storage {
	return &Storage{events: make(map[string]storage.Event)}
}

// Create сохраняет новое событие. Возвращает storage.ErrAlreadyExists, если
// событие с таким ID уже есть, и storage.ErrDateBusy, если у того же
// пользователя уже есть событие, пересекающее запрошенное время.
func (s *Storage) Create(_ context.Context, event storage.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Дубликат ID проверяем до пересечений: create не должен перезаписывать
	// чужую запись, даже если её время не конфликтует.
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

// Update заменяет сохранённую копию события. Возвращает storage.ErrNotFound,
// если ID неизвестен, и storage.ErrDateBusy, если новое время пересекается с
// другим событием того же пользователя.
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
	return nil
}

// Delete удаляет событие по ID. Возвращает storage.ErrNotFound, если события
// с таким ID нет.
func (s *Storage) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.events[id]; !ok {
		return storage.ErrNotFound
	}
	delete(s.events, id)
	return nil
}

// Get возвращает событие с указанным ID.
func (s *Storage) Get(_ context.Context, id string) (storage.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	event, ok := s.events[id]
	if !ok {
		return storage.Event{}, storage.ErrNotFound
	}
	return event, nil
}

// ListByDateRange возвращает события пользователя, интервалы которых
// пересекаются с окном [start, end), отсортированные по времени начала.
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

// overlaps проверяет, занимают ли два события хотя бы один общий момент.
// Интервалы полуоткрытые: [Start, End).
func overlaps(a, b storage.Event) bool {
	return a.Start.Before(b.End()) && b.Start.Before(a.End())
}

// intersectsWindow проверяет, пересекается ли интервал события с [start, end).
func intersectsWindow(e storage.Event, start, end time.Time) bool {
	return e.Start.Before(end) && start.Before(e.End())
}

// sortByStart выполняет in-place сортировку вставкой по Start.
// Выборки здесь небольшие (события одного пользователя за период), поэтому
// сортировка вставкой без лишних аллокаций предпочтительнее импорта "sort".
func sortByStart(events []storage.Event) {
	for i := 1; i < len(events); i++ {
		j := i
		for j > 0 && events[j].Start.Before(events[j-1].Start) {
			events[j], events[j-1] = events[j-1], events[j]
			j--
		}
	}
}
