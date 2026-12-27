package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Доменные ошибки уровня хранилища, которые слой обязан отдавать наружу.
var (
	// ErrNotFound возвращается, когда событие с указанным ID отсутствует.
	ErrNotFound = errors.New("event not found")
	// ErrDateBusy возвращается, когда запрошенное время уже занято другим
	// событием того же пользователя.
	ErrDateBusy = errors.New("the time is already busy")
	// ErrInvalidEvent возвращается, когда событие не проходит доменную
	// проверку обязательных полей (см. Validate).
	ErrInvalidEvent = errors.New("invalid event")
	// ErrAlreadyExists возвращается, когда событие с таким ID уже есть:
	// создание не должно молча перезаписывать чужую запись.
	ErrAlreadyExists = errors.New("event already exists")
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

// Validate проверяет доменные инварианты события. Возвращает ошибку,
// оборачивающую ErrInvalidEvent, поэтому вызывающий код различает её через
// errors.Is. ID здесь не проверяется: при создании его назначает сервис.
func (e Event) Validate() error {
	switch {
	case strings.TrimSpace(e.Title) == "":
		return fmt.Errorf("%w: title is required", ErrInvalidEvent)
	case strings.TrimSpace(e.UserID) == "":
		return fmt.Errorf("%w: user_id is required", ErrInvalidEvent)
	case e.Start.IsZero():
		return fmt.Errorf("%w: start is required", ErrInvalidEvent)
	case e.Duration <= 0:
		return fmt.Errorf("%w: duration must be greater than zero", ErrInvalidEvent)
	case e.NotifyBefore < 0:
		return fmt.Errorf("%w: notify_before must not be negative", ErrInvalidEvent)
	}
	return nil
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
	// ListDueNotifications возвращает события, для которых пора отправить
	// уведомление: notify_before задан, момент уведомления (Start-NotifyBefore)
	// уже наступил и событие ещё не помечено как уведомлённое.
	ListDueNotifications(ctx context.Context, now time.Time) ([]Event, error)
	// MarkNotified помечает событие как уведомлённое, чтобы не слать повторно.
	MarkNotified(ctx context.Context, id string, at time.Time) error
	// DeleteOlderThan удаляет события, начавшиеся раньше before.
	// Возвращает количество удалённых записей.
	DeleteOlderThan(ctx context.Context, before time.Time) (int64, error)
}
