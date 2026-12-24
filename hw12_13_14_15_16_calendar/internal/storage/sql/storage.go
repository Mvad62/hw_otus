package sqlstorage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jmoiron/sqlx"
	// Регистрация драйвера database/sql «postgres»; тип pq.Error нужен,
	// чтобы отличать нарушение уникальности от прочих ошибок БД.
	"github.com/lib/pq"
	"github.com/pressly/goose/v3"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/migrations"
)

// Storage — реализация storage.Storage поверх PostgreSQL.
//
// Длительности (event.Duration, event.NotifyBefore) хранятся в виде
// PostgreSQL INTERVAL: на записи через make_interval(secs => $n), на чтении
// через EXTRACT(EPOCH FROM ...), поэтому поддерживаются дробные секунды.
type Storage struct {
	db  *sqlx.DB
	dsn string
}

// New возвращает Storage с указанным DSN, но ещё не подключённый к базе.
func New(dsn string) *Storage {
	return &Storage{dsn: dsn}
}

// Connect открывает соединение с БД и применяет ожидающие миграции.
func (s *Storage) Connect(ctx context.Context) error {
	db, err := sqlx.ConnectContext(ctx, "postgres", s.dsn)
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	s.db = db

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		_ = db.Close()
		return fmt.Errorf("goose dialect: %w", err)
	}
	if err := goose.UpContext(ctx, db.DB, "."); err != nil {
		_ = db.Close()
		return fmt.Errorf("goose up: %w", err)
	}
	return nil
}

// Close освобождает пул соединений.
func (s *Storage) Close(_ context.Context) error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

type eventRow struct {
	ID           string          `db:"id"`
	Title        string          `db:"title"`
	Description  sql.NullString  `db:"description"`
	Start        time.Time       `db:"start_time"`
	DurationSecs float64         `db:"duration_secs"`
	UserID       string          `db:"user_id"`
	NotifySecs   sql.NullFloat64 `db:"notify_secs"`
}

func (r eventRow) toEvent() storage.Event {
	e := storage.Event{
		ID:       r.ID,
		Title:    r.Title,
		Start:    r.Start,
		Duration: time.Duration(r.DurationSecs * float64(time.Second)),
		UserID:   r.UserID,
	}
	if r.Description.Valid {
		e.Description = r.Description.String
	}
	if r.NotifySecs.Valid {
		e.NotifyBefore = time.Duration(r.NotifySecs.Float64 * float64(time.Second))
	}
	return e
}

const selectColumns = `
	id, title, description, start_time,
	EXTRACT(EPOCH FROM duration)::DOUBLE PRECISION AS duration_secs,
	user_id,
	EXTRACT(EPOCH FROM notify_before)::DOUBLE PRECISION AS notify_secs`

// Create вставляет новое событие, отвергая пересечения по времени у одного
// и того же пользователя и занятый ID.
func (s *Storage) Create(ctx context.Context, event storage.Event) error {
	// Проверка пересечений должна быть атомарной. Одна команда не умеет
	// и проверить, и вставить, поэтому сериализуем через транзакцию.
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer rollbackOnPanic(tx)

	if err := assertNoOverlap(ctx, tx, event.UserID, event.Start, event.Duration, ""); err != nil {
		_ = tx.Rollback()
		return err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO events (id, title, description, start_time, duration, user_id, notify_before)
		VALUES ($1, $2, $3, $4, make_interval(secs => $5), $6, make_interval(secs => $7))`,
		event.ID, event.Title, nullableStr(event.Description),
		event.Start, event.Duration.Seconds(),
		event.UserID, nullableSeconds(event.NotifyBefore),
	)
	if err != nil {
		_ = tx.Rollback()
		// PRIMARY KEY ловит дубликат ID, который не виден проверке пересечений,
		// если событие с этим ID принадлежит другому пользователю.
		if isUniqueViolation(err) {
			return storage.ErrAlreadyExists
		}
		return fmt.Errorf("insert event: %w", err)
	}
	return tx.Commit()
}

// Update заменяет сохранённую копию события с тем же event.ID.
func (s *Storage) Update(ctx context.Context, event storage.Event) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer rollbackOnPanic(tx)

	var oldUserID string
	err = tx.GetContext(ctx, &oldUserID, `SELECT user_id FROM events WHERE id = $1 FOR UPDATE`, event.ID)
	if errors.Is(err, sql.ErrNoRows) {
		_ = tx.Rollback()
		return storage.ErrNotFound
	}
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("check exists: %w", err)
	}
	if err := lockUserIDs(ctx, tx, oldUserID, event.UserID); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := assertNoOverlap(ctx, tx, event.UserID, event.Start, event.Duration, event.ID); err != nil {
		_ = tx.Rollback()
		return err
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE events
		SET title         = $2,
		    description   = $3,
		    start_time    = $4,
		    duration      = make_interval(secs => $5),
		    user_id       = $6,
		    notify_before = make_interval(secs => $7),
		    notified_at   = NULL
		WHERE id = $1`,
		event.ID, event.Title, nullableStr(event.Description),
		event.Start, event.Duration.Seconds(),
		event.UserID, nullableSeconds(event.NotifyBefore),
	)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("update event: %w", err)
	}
	return tx.Commit()
}

// Delete удаляет событие по ID.
func (s *Storage) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM events WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete event: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return storage.ErrNotFound
	}
	return nil
}

// Get возвращает одно событие по ID.
func (s *Storage) Get(ctx context.Context, id string) (storage.Event, error) {
	var row eventRow
	q := fmt.Sprintf(`SELECT %s FROM events WHERE id = $1`, selectColumns)
	if err := s.db.GetContext(ctx, &row, q, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return storage.Event{}, storage.ErrNotFound
		}
		return storage.Event{}, fmt.Errorf("get event: %w", err)
	}
	return row.toEvent(), nil
}

// ListByDateRange возвращает события пользователя, интервалы которых
// пересекаются с окном [start, end), отсортированные по времени начала.
func (s *Storage) ListByDateRange(ctx context.Context, userID string, start, end time.Time) ([]storage.Event, error) {
	q := fmt.Sprintf(`SELECT %s FROM events
		WHERE user_id = $1
		  AND start_time < $3
		  AND start_time + duration > $2
		ORDER BY start_time ASC`, selectColumns)

	var rows []eventRow
	if err := s.db.SelectContext(ctx, &rows, q, userID, start, end); err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	out := make([]storage.Event, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toEvent())
	}
	return out, nil
}

// ListDueNotifications returns events that have notify_before set, whose
// notification moment (start_time - notify_before) has already arrived and
// that have not been marked as notified yet.
func (s *Storage) ListDueNotifications(ctx context.Context, now time.Time) ([]storage.Event, error) {
	q := fmt.Sprintf(`SELECT %s FROM events
		WHERE notify_before IS NOT NULL
		  AND notified_at IS NULL
		  AND start_time - notify_before <= $1
		ORDER BY start_time ASC`, selectColumns)

	var rows []eventRow
	if err := s.db.SelectContext(ctx, &rows, q, now); err != nil {
		return nil, fmt.Errorf("list due notifications: %w", err)
	}
	out := make([]storage.Event, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toEvent())
	}
	return out, nil
}

// MarkNotified marks the event as notified so the scheduler does not send
// a reminder for it again.
func (s *Storage) MarkNotified(ctx context.Context, id string, at time.Time) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE events SET notified_at = $2 WHERE id = $1`, id, at)
	if err != nil {
		return fmt.Errorf("mark notified: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return storage.ErrNotFound
	}
	return nil
}

// DeleteOlderThan removes events that started before before and returns
// the number of deleted records.
func (s *Storage) DeleteOlderThan(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM events WHERE start_time < $1`, before)
	if err != nil {
		return 0, fmt.Errorf("delete old events: %w", err)
	}
	deleted, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("rows affected: %w", err)
	}
	return deleted, nil
}

// assertNoOverlap возвращает storage.ErrDateBusy, если какое-либо событие
// пользователя userID пересекается с [start, start+duration), опционально
// исключая событие с ID = excludeID.
func assertNoOverlap(
	ctx context.Context,
	tx *sqlx.Tx,
	userID string,
	start time.Time,
	duration time.Duration,
	excludeID string,
) error {
	if err := lockUserIDs(ctx, tx, userID); err != nil {
		return err
	}
	end := start.Add(duration)
	q := `SELECT EXISTS(
		SELECT 1 FROM events
		WHERE user_id = $1
		  AND start_time < $3
		  AND start_time + duration > $2
		  AND ($4 = '' OR id <> $4)
	)`
	var conflict bool
	if err := tx.GetContext(ctx, &conflict, q, userID, start, end, excludeID); err != nil {
		return fmt.Errorf("overlap check: %w", err)
	}
	if conflict {
		return storage.ErrDateBusy
	}
	return nil
}

// isUniqueViolation сообщает, что ошибка БД — нарушение уникальности
// (SQLSTATE 23505): так PRIMARY KEY сигнализирует о занятом ID события.
func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

func nullableStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableSeconds(duration time.Duration) any {
	if duration <= 0 {
		return nil
	}
	return duration.Seconds()
}

func lockUserIDs(ctx context.Context, tx *sqlx.Tx, userIDs ...string) error {
	unique := make(map[string]struct{}, len(userIDs))
	for _, userID := range userIDs {
		if userID != "" {
			unique[userID] = struct{}{}
		}
	}
	sorted := make([]string, 0, len(unique))
	for userID := range unique {
		sorted = append(sorted, userID)
	}
	sort.Strings(sorted)
	for _, userID := range sorted {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, userID); err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
	}
	return nil
}

func rollbackOnPanic(tx *sqlx.Tx) {
	if tx == nil {
		return
	}
	// Пытаемся откатить; если транзакция уже закоммичена — это no-op.
	_ = tx.Rollback()
}
