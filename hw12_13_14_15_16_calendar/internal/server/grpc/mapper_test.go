package internalgrpc

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventv1 "github.com/fixme_my_friend/hw12_13_14_15_calendar/api/event/v1"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

func TestEventRoundTrip(t *testing.T) {
	start := at(2026, time.May, 1, 10)
	want := storage.Event{
		ID:           "e1",
		Title:        "встреча",
		Description:  "обсудить план",
		Start:        start,
		Duration:     90 * time.Minute,
		UserID:       "u1",
		NotifyBefore: 15 * time.Minute,
	}

	got := toDomain(fromDomain(want))
	if got != want {
		t.Fatalf("round trip = %+v, want %+v", got, want)
	}
}

func TestFromDomainUsesProtobufWellKnownTypes(t *testing.T) {
	// Время передаётся в UTC, длительности — наносекундами в durationpb.
	event := storage.Event{
		ID:       "e2",
		Start:    at(2026, time.January, 1, 0).In(time.FixedZone("msk", 3*3600)),
		Duration: time.Hour,
	}

	pb := fromDomain(event)
	if got := pb.GetStart().AsTime(); !got.Equal(event.Start) || got.Location() != time.UTC {
		t.Fatalf("start = %v (%s), want the same instant in UTC", got, got.Location())
	}
	if pb.GetDuration().AsDuration() != time.Hour {
		t.Fatalf("duration = %v, want 1h", pb.GetDuration().AsDuration())
	}
	if pb.GetNotifyBefore().AsDuration() != 0 {
		t.Fatal("absent notify_before must serialize as a zero duration")
	}
}

func TestToDomainIsNilSafe(t *testing.T) {
	if got := toDomain(nil); got != (storage.Event{}) {
		t.Fatalf("toDomain(nil) = %+v, want the zero event", got)
	}

	// Сообщение без полей времени не должно паниковать.
	got := toDomain(&eventv1.Event{Title: "только заголовок"})
	if got.Title != "только заголовок" || !got.Start.IsZero() || got.Duration != 0 {
		t.Fatalf("toDomain = %+v", got)
	}
}

func TestEventsFromDomain(t *testing.T) {
	if got := eventsFromDomain(nil); len(got) != 0 {
		t.Fatalf("nil slice -> %v, want an empty list", got)
	}

	events := []storage.Event{{ID: "a"}, {ID: "b"}}
	got := eventsFromDomain(events)
	if len(got) != 2 || got[0].GetId() != "a" || got[1].GetId() != "b" {
		t.Fatalf("mapped events = %v", got)
	}
}

func TestTimestampAndDurationValue(t *testing.T) {
	if got := timestampValue(nil); !got.IsZero() {
		t.Errorf("timestampValue(nil) = %v, want zero", got)
	}
	if got := durationValue(nil); got != 0 {
		t.Errorf("durationValue(nil) = %v, want 0", got)
	}

	want := at(2026, time.February, 3, 4)
	if got := timestampValue(timestamppb.New(want)); !got.Equal(want) {
		t.Errorf("timestampValue = %v, want %v", got, want)
	}
	if got := durationValue(durationpb.New(2 * time.Hour)); got != 2*time.Hour {
		t.Errorf("durationValue = %v, want 2h", got)
	}
}
