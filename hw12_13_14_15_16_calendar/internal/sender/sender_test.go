package sender

import (
	"context"
	"testing"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/queue"
)

type nopLogger struct {
	infos int
}

func (l *nopLogger) Info(string, ...any)  { l.infos++ }
func (l *nopLogger) Error(string, ...any) {}

// fakeConsumer feeds pre-set messages to the handler.
type fakeConsumer struct {
	bodies [][]byte
	closed bool
}

func (c *fakeConsumer) Consume(ctx context.Context, handler func(context.Context, []byte) error) error {
	for _, body := range c.bodies {
		if err := handler(ctx, body); err != nil {
			return err
		}
	}
	return nil
}

func (c *fakeConsumer) Close() error {
	c.closed = true
	return nil
}

func TestRun_LogsNotification(t *testing.T) {
	body, err := queue.Encode(queue.Notification{
		EventID:   "e1",
		Title:     "hello",
		EventDate: time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC),
		UserID:    "u1",
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	log := &nopLogger{}
	s := New(&fakeConsumer{bodies: [][]byte{body}}, log)
	if err := s.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if log.infos != 1 {
		t.Fatalf("logged %d times, want 1", log.infos)
	}
}

func TestHandle_BadJSON(t *testing.T) {
	log := &nopLogger{}
	s := New(&fakeConsumer{}, log)
	if err := s.handle(context.Background(), []byte("{bad")); err == nil {
		t.Fatal("expected error for bad JSON")
	}
	if log.infos != 0 {
		t.Fatalf("bad payload must not be logged as sent, got %d", log.infos)
	}
}
