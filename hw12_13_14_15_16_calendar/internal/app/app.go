package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

// Logger — узкий контракт логирования, от которого зависит прикладной слой.
// Подойдёт любая реализация с этими методами (например, наш wrapper над slog).
type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// App — главный объект сервиса, собираемый в main(): тонкий фасад над
// хранилищем, добавляющий доменную валидацию, назначение идентификаторов и
// логирование. HTTP- и gRPC-серверы (ДЗ13) зависят от этого пакета, но не
// наоборот — календарь ничего не знает о коде серверов.
type App struct {
	logger  Logger
	storage storage.Storage
}

// New конструирует App с внедрёнными зависимостями.
func New(logger Logger, store storage.Storage) *App {
	return &App{logger: logger, storage: store}
}

// CreateEvent сохраняет новое событие и возвращает его же с заполненным ID:
// если клиент ID не прислал, генерируем UUID.
//
// Присланный клиентом ID разрешён, но он не должен перезаписывать чужое
// событие: занятый ID отвергается ошибкой storage.ErrAlreadyExists, которую
// API отдаёт как 409 Conflict (gRPC — AlreadyExists).
func (a *App) CreateEvent(ctx context.Context, event storage.Event) (storage.Event, error) {
	if event.ID == "" {
		id, err := newEventID()
		if err != nil {
			a.logger.Error("generate event id failed", "err", err)
			return storage.Event{}, err
		}
		event.ID = id
	} else if err := a.ensureIDFree(ctx, event.ID); err != nil {
		a.logger.Error("create event rejected", "id", event.ID, "err", err)
		return storage.Event{}, err
	}

	if err := event.Validate(); err != nil {
		a.logger.Error("create event rejected", "id", event.ID, "err", err)
		return storage.Event{}, err
	}

	if err := a.storage.Create(ctx, event); err != nil {
		a.logger.Error("create event failed", "id", event.ID, "err", err)
		return storage.Event{}, err
	}
	a.logger.Info("event created", "id", event.ID, "user", event.UserID)
	return event, nil
}

// ensureIDFree проверяет, что идентификатор ещё никем не занят. Хранилище
// тоже отвергает дубликаты (конкурентная вставка), здесь же мы получаем
// предсказуемую ошибку до записи.
func (a *App) ensureIDFree(ctx context.Context, id string) error {
	_, err := a.storage.Get(ctx, id)
	switch {
	case err == nil:
		return fmt.Errorf("%w: id %q is already taken", storage.ErrAlreadyExists, id)
	case errors.Is(err, storage.ErrNotFound):
		return nil
	default:
		return err
	}
}

// UpdateEvent обновляет существующее событие. ID обязателен: по нему
// хранилище находит запись, а проверка пересечений исключает само событие.
func (a *App) UpdateEvent(ctx context.Context, event storage.Event) error {
	if event.ID == "" {
		err := fmt.Errorf("%w: id is required to update an event", storage.ErrInvalidEvent)
		a.logger.Error("update event rejected", "err", err)
		return err
	}
	if err := event.Validate(); err != nil {
		a.logger.Error("update event rejected", "id", event.ID, "err", err)
		return err
	}
	if err := a.storage.Update(ctx, event); err != nil {
		a.logger.Error("update event failed", "id", event.ID, "err", err)
		return err
	}
	a.logger.Info("event updated", "id", event.ID)
	return nil
}

// DeleteEvent удаляет событие по ID.
func (a *App) DeleteEvent(ctx context.Context, id string) error {
	if err := a.storage.Delete(ctx, id); err != nil {
		a.logger.Error("delete event failed", "id", id, "err", err)
		return err
	}
	a.logger.Info("event deleted", "id", id)
	return nil
}

// GetEvent возвращает одно событие по ID.
func (a *App) GetEvent(ctx context.Context, id string) (storage.Event, error) {
	event, err := a.storage.Get(ctx, id)
	if err != nil {
		a.logger.Error("get event failed", "id", id, "err", err)
		return storage.Event{}, err
	}
	return event, nil
}

// ListEvents возвращает события пользователя, пересекающиеся с [start, end).
func (a *App) ListEvents(ctx context.Context, userID string, start, end time.Time) ([]storage.Event, error) {
	if userID == "" {
		err := fmt.Errorf("%w: user_id is required to list events", storage.ErrInvalidEvent)
		a.logger.Error("list events rejected", "err", err)
		return nil, err
	}
	if !end.After(start) {
		err := fmt.Errorf("%w: end must be after start", storage.ErrInvalidEvent)
		a.logger.Error("list events rejected", "user", userID, "err", err)
		return nil, err
	}
	return a.list(ctx, userID, start, end)
}

// ListEventsForDay возвращает события пользователя на сутки, содержащие day.
func (a *App) ListEventsForDay(ctx context.Context, userID string, day time.Time) ([]storage.Event, error) {
	return a.listPeriod(ctx, userID, day, dayRange)
}

// ListEventsForWeek возвращает события пользователя на неделю (пн–вс),
// содержащую day.
func (a *App) ListEventsForWeek(ctx context.Context, userID string, day time.Time) ([]storage.Event, error) {
	return a.listPeriod(ctx, userID, day, weekRange)
}

// ListEventsForMonth возвращает события пользователя на календарный месяц,
// содержащий day.
func (a *App) ListEventsForMonth(ctx context.Context, userID string, day time.Time) ([]storage.Event, error) {
	return a.listPeriod(ctx, userID, day, monthRange)
}

// listPeriod приводит дату к границам периода и делегует запрос хранилищу.
func (a *App) listPeriod(
	ctx context.Context,
	userID string,
	day time.Time,
	rangeOf func(time.Time) (time.Time, time.Time),
) ([]storage.Event, error) {
	if userID == "" {
		err := fmt.Errorf("%w: user_id is required to list events", storage.ErrInvalidEvent)
		a.logger.Error("list events rejected", "err", err)
		return nil, err
	}
	start, end := rangeOf(day)
	return a.list(ctx, userID, start, end)
}

// list — единственная точка обращения к листингу хранилища.
func (a *App) list(ctx context.Context, userID string, start, end time.Time) ([]storage.Event, error) {
	events, err := a.storage.ListByDateRange(ctx, userID, start, end)
	if err != nil {
		a.logger.Error("list events failed", "user", userID, "err", err)
		return nil, err
	}
	return events, nil
}
