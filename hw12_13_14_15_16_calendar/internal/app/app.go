package app

import (
	"context"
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

// App — главный объект сервиса, собираемый в main(). В рамках ДЗ12 это тонкая
// фасад над хранилищем; в следующих работах поверх него появятся HTTP/gRPC.
type App struct {
	logger  Logger
	storage storage.Storage
}

// New конструирует App с внедрёнными зависимостями.
func New(logger Logger, store storage.Storage) *App {
	return &App{logger: logger, storage: store}
}

// Ping — заглушка для hello-world эндпоинта, демонстрирующая, что HTTP-сервер
// действительно связан с прикладным слоем. Будет удалена, когда появятся
// настоящие обработчики (ДЗ13).
func (a *App) Ping() string { return "ok" }

// CreateEvent сохраняет новое событие.
func (a *App) CreateEvent(ctx context.Context, event storage.Event) error {
	if err := a.storage.Create(ctx, event); err != nil {
		a.logger.Error("create event failed", "id", event.ID, "err", err)
		return err
	}
	a.logger.Info("event created", "id", event.ID, "user", event.UserID)
	return nil
}

// UpdateEvent обновляет существующее событие.
func (a *App) UpdateEvent(ctx context.Context, event storage.Event) error {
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
	events, err := a.storage.ListByDateRange(ctx, userID, start, end)
	if err != nil {
		a.logger.Error("list events failed", "user", userID, "err", err)
		return nil, err
	}
	return events, nil
}
