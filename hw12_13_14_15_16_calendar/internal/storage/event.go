package storage

import (
	"context"
	"errors"
	"time"
)

// Доменные ошибки уровня хранилища, которые слой обязан отдавать наружу.
var (
	// ErrNotFound возвращается, когда событие с указанным ID отсутствует.
	ErrNotFound = errors.New("event not found")
	// ErrDateBusy возвращается, когда запрошенное время уже занято другим
	// событием того же пользователя.
	ErrDateBusy = errors.New("the time is already busy")
)

// Event — основная сущность сервиса «Календарь».
type Event struct {
	ID           string
	Title        string
	Description  string
	Start        time.Time
	Duration     time.Duration
	UserID       string
	NotifyBefore time.Duration
}

// End возвращает момент окончания события.
func (e Event) End() time.Time {
	return e.Start.Add(e.Duration)
}

// Storage абстрагирует хранение календарных событий. Обе реализации —
// in-memory и SQL — удовлетворяют этому интерфейсу, а остальное приложение
// зависит от него (принцип инверсии зависимостей).
type Storage interface {
	Create(ctx context.Context, event Event) error
	Update(ctx context.Context, event Event) error
	Delete(ctx context.Context, id string) error
	Get(ctx context.Context, id string) (Event, error)
	ListByDateRange(ctx context.Context, userID string, start, end time.Time) ([]Event, error)
}
