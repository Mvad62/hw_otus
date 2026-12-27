// Package scheduler implements the background reminder process: it scans the
// calendar storage for events that are due a notification, publishes them to
// the message queue and periodically deletes events older than one year.
package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/queue"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

// Logger is the narrow logging contract used by the scheduler loop.
type Logger interface {
	Info(msg string, args ...any)
	Error(msg string, args ...any)
}

// Config tunes the scheduler loop.
type Config struct {
	// ScanInterval is how often the storage is scanned. Defaults to 1m.
	ScanInterval time.Duration
	// Retain is how long past events are kept. Defaults to 1 year.
	Retain time.Duration
}

const (
	defaultScanInterval = time.Minute
	defaultRetain       = 365 * 24 * time.Hour
)

// Scheduler runs the periodic scan / publish / cleanup loop.
type Scheduler struct {
	store storage.Storage
	pub   queue.Publisher
	log   Logger
	cfg   Config
	now   func() time.Time
}

// New builds a Scheduler with the given dependencies.
func New(store storage.Storage, pub queue.Publisher, log Logger, cfg Config) *Scheduler {
	if cfg.ScanInterval <= 0 {
		cfg.ScanInterval = defaultScanInterval
	}
	if cfg.Retain <= 0 {
		cfg.Retain = defaultRetain
	}
	return &Scheduler{store: store, pub: pub, log: log, cfg: cfg, now: time.Now}
}

// Run blocks until ctx is cancelled, executing one tick immediately and then
// on every ScanInterval.
func (s *Scheduler) Run(ctx context.Context) error {
	ticker := time.NewTicker(s.cfg.ScanInterval)
	defer ticker.Stop()

	if err := s.Tick(ctx); err != nil {
		// A failed first tick is logged inside Tick; keep the loop alive
		// so a transient storage/queue outage recovers on the next tick.
		s.log.Error("scheduler tick failed", "err", err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := s.Tick(ctx); err != nil {
				s.log.Error("scheduler tick failed", "err", err)
			}
		}
	}
}

// Tick performs one scan: publish due notifications, then delete old events.
// Publish failures leave the event unmarked so the next tick retries it.
func (s *Scheduler) Tick(ctx context.Context) error {
	now := s.now()

	events, err := s.store.ListDueNotifications(ctx, now)
	if err != nil {
		return fmt.Errorf("list due notifications: %w", err)
	}

	for _, event := range events {
		body, err := queue.Encode(queue.Notification{
			EventID:   event.ID,
			Title:     event.Title,
			EventDate: event.Start,
			UserID:    event.UserID,
		})
		if err != nil {
			s.log.Error("encode notification failed", "id", event.ID, "err", err)
			continue
		}
		if err := s.pub.Publish(ctx, body); err != nil {
			// Leave notified_at unset: the next tick will retry.
			s.log.Error("publish notification failed", "id", event.ID, "err", err)
			continue
		}
		if err := s.store.MarkNotified(ctx, event.ID, now); err != nil {
			s.log.Error("mark notified failed", "id", event.ID, "err", err)
			continue
		}
		s.log.Info("notification queued",
			"id", event.ID, "user", event.UserID, "title", event.Title)
	}

	deleted, err := s.store.DeleteOlderThan(ctx, now.Add(-s.cfg.Retain))
	if err != nil {
		return fmt.Errorf("delete old events: %w", err)
	}
	if deleted > 0 {
		s.log.Info("old events deleted", "count", deleted, "before", now.Add(-s.cfg.Retain))
	}
	return nil
}
