package queue

import (
	"encoding/json"
	"fmt"
	"time"
)

// Notification — временная сущность «Уведомление» (см. docs/CALENDAR.MD).
// В БД не хранится: складывается в очередь для рассыльщика.
type Notification struct {
	EventID   string    `json:"event_id"`
	Title     string    `json:"title"`
	EventDate time.Time `json:"event_date"`
	UserID    string    `json:"user_id"`
}

// Encode сериализует уведомление в JSON для публикации в очередь.
func Encode(n Notification) ([]byte, error) {
	body, err := json.Marshal(n)
	if err != nil {
		return nil, fmt.Errorf("encode notification: %w", err)
	}
	return body, nil
}

// Decode разбирает JSON-сообщение очереди в уведомление.
func Decode(body []byte) (Notification, error) {
	var n Notification
	if err := json.Unmarshal(body, &n); err != nil {
		return Notification{}, fmt.Errorf("decode notification: %w", err)
	}
	return n, nil
}
