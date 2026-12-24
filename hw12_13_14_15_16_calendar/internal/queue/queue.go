package queue

import "context"

// Config — параметры подключения к очереди сообщений.
type Config struct {
	URL        string
	Exchange   string
	Queue      string
	RoutingKey string
}

// Publisher публикует сериализованные сообщения в очередь.
//
// Граница — []byte: сериализацией занимается вызывающая сторона
// (планировщик), поэтому реализация очереди не навязывает формат.
type Publisher interface {
	Publish(ctx context.Context, body []byte) error
	Close() error
}

// Consumer читает сообщения из очереди и передаёт их в handler.
//
// Возврат nil из handler подтверждает сообщение (Ack); ошибка —
// отклоняет его без повторной постановки (Nack requeue=false).
type Consumer interface {
	Consume(ctx context.Context, handler func(ctx context.Context, body []byte) error) error
	Close() error
}
