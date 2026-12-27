// Package sender implements the notification delivery process: it consumes
// reminder messages from the queue and "sends" them by writing to the log
// (real delivery is out of scope for the homework).
package sender

import (
	"context"
	"fmt"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/queue"
)

// Logger is the narrow logging contract used by the sender loop.
type Logger interface {
	Info(msg string, args ...any)
	Error(msg string, args ...any)
}

// Sender consumes notifications and logs them.
type Sender struct {
	cons queue.Consumer
	log  Logger
}

// New builds a Sender over the given consumer.
func New(cons queue.Consumer, log Logger) *Sender {
	return &Sender{cons: cons, log: log}
}

// Run blocks consuming messages until ctx is cancelled or the consumer fails.
func (s *Sender) Run(ctx context.Context) error {
	return s.cons.Consume(ctx, s.handle)
}

// handle decodes one notification and logs it. Returning an error nacks the
// message (no requeue) so a poison payload cannot spin forever.
func (s *Sender) handle(_ context.Context, body []byte) error {
	n, err := queue.Decode(body)
	if err != nil {
		return fmt.Errorf("sender: %w", err)
	}
	s.log.Info("notification sent",
		"event_id", n.EventID,
		"title", n.Title,
		"event_date", n.EventDate,
		"user_id", n.UserID,
	)
	return nil
}
