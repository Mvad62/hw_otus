package app

import (
	"time"
)

// Неделя в сервисе начинается с понедельника (ISO 8601), все границы
// интервалов — в UTC и все интервалы полуоткрытые: [start, end).
// Полуоткрытость согласована с инвариантом хранилища: два события
// пересекаются тогда и только тогда, когда start1 < end2 и start2 < end1.

// dayRange возвращает границы суток, в которые попадает t.
func dayRange(t time.Time) (start, end time.Time) {
	utc := t.UTC()
	start = time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 0, 1)
}

// weekRange возвращает границы недели (понедельник — воскресенье),
// в которую попадает t.
func weekRange(t time.Time) (start, end time.Time) {
	start, _ = dayRange(t)
	// time.Sunday == 0, time.Monday == 1: сдвигаем так, чтобы понедельник
	// оказался нулевым днём недели.
	offset := (int(start.Weekday()) + 6) % 7
	start = start.AddDate(0, 0, -offset)
	return start, start.AddDate(0, 0, 7)
}

// monthRange возвращает границы календарного месяца, в который попадает t.
func monthRange(t time.Time) (start, end time.Time) {
	utc := t.UTC()
	start = time.Date(utc.Year(), utc.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}
