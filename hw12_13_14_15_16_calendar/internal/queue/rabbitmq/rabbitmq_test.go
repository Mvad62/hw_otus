package rabbitmq

import (
	"context"
	"testing"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/queue"
)

type nopLogger struct{}

func (nopLogger) Info(string, ...any)  {}
func (nopLogger) Warn(string, ...any)  {}
func (nopLogger) Error(string, ...any) {}

func TestNew_InvalidURL(t *testing.T) {
	// Short deadline: the retry loop aborts on ctx and still returns an error.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	cfg := queue.Config{URL: "amqp://127.0.0.1:1/", Exchange: "x", Queue: "q", RoutingKey: "r"}
	if _, err := New(ctx, cfg, nopLogger{}); err == nil {
		t.Fatal("expected error for unreachable broker")
	}
}

func TestRabbit_ImplementsQueueInterfaces(_ *testing.T) {
	// Compile-time assertions: Rabbit must satisfy the contracts the
	// scheduler and sender depend on.
	var _ queue.Publisher = (*Rabbit)(nil)
	var _ queue.Consumer = (*Rabbit)(nil)
}
