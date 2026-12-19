package app

import (
	"testing"
	"time"
)

// utc — конструктор времени в UTC для таблиц тестов.
func utc(year int, month time.Month, day, hour int) time.Time {
	return time.Date(year, month, day, hour, 0, 0, 0, time.UTC)
}

func TestDayRange(t *testing.T) {
	tests := []struct {
		name string
		in   time.Time
		want [2]time.Time
	}{
		{
			name: "середина дня",
			in:   utc(2026, time.May, 1, 13),
			want: [2]time.Time{utc(2026, time.May, 1, 0), utc(2026, time.May, 2, 0)},
		},
		{
			name: "граница суток полуоткрыта",
			in:   utc(2026, time.May, 2, 0),
			want: [2]time.Time{utc(2026, time.May, 2, 0), utc(2026, time.May, 3, 0)},
		},
		{
			name: "конец года",
			in:   utc(2026, time.December, 31, 23),
			want: [2]time.Time{utc(2026, time.December, 31, 0), utc(2027, time.January, 1, 0)},
		},
		{
			name: "смещение приводится к UTC",
			in:   time.Date(2026, time.May, 1, 2, 0, 0, 0, time.FixedZone("msk", 3*3600)),
			want: [2]time.Time{utc(2026, time.April, 30, 0), utc(2026, time.May, 1, 0)},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			start, end := dayRange(tc.in)
			if !start.Equal(tc.want[0]) || !end.Equal(tc.want[1]) {
				t.Fatalf("dayRange(%v) = [%v, %v), want [%v, %v)",
					tc.in, start, end, tc.want[0], tc.want[1])
			}
			if end.Sub(start) != 24*time.Hour {
				t.Errorf("day length = %v, want 24h", end.Sub(start))
			}
		})
	}
}

func TestWeekRangeStartsOnMonday(t *testing.T) {
	tests := []struct {
		name string
		in   time.Time
		want [2]time.Time
	}{
		{
			name: "четверг внутри недели",
			in:   utc(2026, time.January, 1, 12), // четверг
			want: [2]time.Time{utc(2025, time.December, 29, 0), utc(2026, time.January, 5, 0)},
		},
		{
			name: "понедельник — начало интервала",
			in:   utc(2026, time.January, 5, 0),
			want: [2]time.Time{utc(2026, time.January, 5, 0), utc(2026, time.January, 12, 0)},
		},
		{
			name: "воскресенье — последний день",
			in:   utc(2026, time.January, 4, 23),
			want: [2]time.Time{utc(2025, time.December, 29, 0), utc(2026, time.January, 5, 0)},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			start, end := weekRange(tc.in)
			if !start.Equal(tc.want[0]) || !end.Equal(tc.want[1]) {
				t.Fatalf("weekRange(%v) = [%v, %v), want [%v, %v)",
					tc.in, start, end, tc.want[0], tc.want[1])
			}
			if start.Weekday() != time.Monday {
				t.Errorf("week start must be Monday, got %v", start.Weekday())
			}
			if end.Sub(start) != 7*24*time.Hour {
				t.Errorf("week length = %v, want 168h", end.Sub(start))
			}
		})
	}
}

func TestMonthRange(t *testing.T) {
	tests := []struct {
		name string
		in   time.Time
		want [2]time.Time
	}{
		{
			name: "обычный месяц",
			in:   utc(2026, time.February, 15, 10),
			want: [2]time.Time{utc(2026, time.February, 1, 0), utc(2026, time.March, 1, 0)},
		},
		{
			name: "високосный февраль заканчивается 29-м",
			in:   utc(2028, time.February, 29, 0),
			want: [2]time.Time{utc(2028, time.February, 1, 0), utc(2028, time.March, 1, 0)},
		},
		{
			name: "декабрь переходит в следующий год",
			in:   utc(2026, time.December, 31, 23),
			want: [2]time.Time{utc(2026, time.December, 1, 0), utc(2027, time.January, 1, 0)},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			start, end := monthRange(tc.in)
			if !start.Equal(tc.want[0]) || !end.Equal(tc.want[1]) {
				t.Fatalf("monthRange(%v) = [%v, %v), want [%v, %v)",
					tc.in, start, end, tc.want[0], tc.want[1])
			}
			if start.Day() != 1 || start.Hour() != 0 {
				t.Errorf("month start = %v, want first day 00:00 UTC", start)
			}
		})
	}
}

func TestNewEventID(t *testing.T) {
	seen := make(map[string]struct{}, 128)
	for i := 0; i < 128; i++ {
		id, err := newEventID()
		if err != nil {
			t.Fatalf("newEventID: %v", err)
		}
		if len(id) != 36 {
			t.Fatalf("id %q: want UUID length 36", id)
		}
		// Версия 4 и вариант RFC 4122 (старший бит третьего группы).
		if id[14] != '4' || id[19] < '8' || id[19] > 'b' {
			t.Fatalf("id %q is not a variant-1 version-4 UUID", id)
		}
		if _, ok := seen[id]; ok {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = struct{}{}
	}
}
