// Package rabbitmq implements queue.Publisher and queue.Consumer on top of
// RabbitMQ (amqp091-go). Business processes depend on the queue interfaces,
// never on this package's types.
package rabbitmq

import (
	"context"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/queue"
)

// Logger is the narrow logging contract used by the client.
type Logger interface {
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

const (
	exchangeKind    = "direct"
	exchangeDurable = true
	queueDurable    = true
	// publishTimeout bounds a single Publish call so a hung broker cannot
	// stall the scheduler tick forever.
	publishTimeout = 10 * time.Second
)

// Rabbit is a RabbitMQ connection with a declared topology
// (exchange + queue + binding). It satisfies both queue.Publisher and
// queue.Consumer.
type Rabbit struct {
	conn  *amqp.Connection
	ch    *amqp.Channel
	cfg   queue.Config
	log   Logger
	queue string
}

// New connects to RabbitMQ, declares the topology and returns a ready client.
// The declare is idempotent, so scheduler and sender may start in any order.
// A few short retries help when the broker is still booting.
func New(ctx context.Context, cfg queue.Config, log Logger) (*Rabbit, error) {
	const attempts = 5

	var lastErr error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(i) * 500 * time.Millisecond):
			}
		}
		r, err := connect(cfg, log)
		if err == nil {
			return r, nil
		}
		lastErr = err
		log.Warn("rabbitmq connect failed", "attempt", i+1, "err", err)
	}
	return nil, fmt.Errorf("connect rabbitmq: %w", lastErr)
}

func connect(cfg queue.Config, log Logger) (*Rabbit, error) {
	conn, err := amqp.Dial(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", cfg.URL, err)
	}
	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open channel: %w", err)
	}

	if err := ch.ExchangeDeclare(cfg.Exchange, exchangeKind, exchangeDurable, false, false, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("declare exchange %q: %w", cfg.Exchange, err)
	}
	q, err := ch.QueueDeclare(cfg.Queue, queueDurable, false, false, false, nil)
	if err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("declare queue %q: %w", cfg.Queue, err)
	}
	if err := ch.QueueBind(q.Name, cfg.RoutingKey, cfg.Exchange, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("bind queue %q: %w", cfg.Queue, err)
	}

	log.Info("rabbitmq topology ready",
		"exchange", cfg.Exchange, "queue", q.Name, "routing_key", cfg.RoutingKey)
	return &Rabbit{conn: conn, ch: ch, cfg: cfg, log: log, queue: q.Name}, nil
}

// Publish sends a persistent message to the configured exchange.
func (r *Rabbit) Publish(ctx context.Context, body []byte) error {
	ctx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()

	err := r.ch.PublishWithContext(ctx, r.cfg.Exchange, r.cfg.RoutingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Body:         body,
	})
	if err != nil {
		return fmt.Errorf("publish to %q: %w", r.cfg.Queue, err)
	}
	return nil
}

// Consume reads messages until ctx is cancelled. handler returning nil acks
// the message; a non-nil error nacks it without requeue.
func (r *Rabbit) Consume(ctx context.Context, handler func(ctx context.Context, body []byte) error) error {
	deliveries, err := r.ch.Consume(r.queue, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume from %q: %w", r.queue, err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("delivery channel closed")
			}
			if err := handler(ctx, d.Body); err != nil {
				r.log.Error("notification rejected", "err", err)
				if nackErr := d.Nack(false, false); nackErr != nil {
					r.log.Error("nack failed", "err", nackErr)
				}
				continue
			}
			if ackErr := d.Ack(false); ackErr != nil {
				r.log.Error("ack failed", "err", ackErr)
			}
		}
	}
}

// Close releases the channel and the connection.
func (r *Rabbit) Close() error {
	var firstErr error
	if r.ch != nil {
		if err := r.ch.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if r.conn != nil {
		if err := r.conn.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
