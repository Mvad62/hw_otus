package queue

import (
	"testing"
	"time"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	original := Notification{
		EventID:   "evt-1",
		Title:     "Standup",
		EventDate: time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC),
		UserID:    "user-42",
	}

	body, err := Encode(original)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	got, err := Decode(body)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got != original {
		t.Fatalf("round trip mismatch:\n got  %+v\n want %+v", got, original)
	}
}

func TestEncodeJSONFieldNames(t *testing.T) {
	body, err := Encode(Notification{
		EventID:   "e",
		Title:     "t",
		EventDate: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		UserID:    "u",
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	want := `{"event_id":"e","title":"t","event_date":"2026-01-02T03:04:05Z","user_id":"u"}`
	if string(body) != want {
		t.Fatalf("json mismatch:\n got  %s\n want %s", body, want)
	}
}

func TestDecodeInvalidJSON(t *testing.T) {
	if _, err := Decode([]byte("{not-json")); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}
