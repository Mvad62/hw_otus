package app

import (
	"crypto/rand"
	"fmt"
)

// newEventID возвращает случайный идентификатор события в формате UUID v4.
// Используется crypto/rand, а не math/rand: вероятность коллизии между
// параллельными запросами на создание должна быть пренебрежимо малой.
// Отдельные библиотеки для этого не нужны.
func newEventID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate event id: %w", err)
	}

	// Биты версии (4) и варианта (RFC 4122).
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
