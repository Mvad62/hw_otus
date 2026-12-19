package internalgrpc

import (
	"time"

	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventv1 "github.com/fixme_my_friend/hw12_13_14_15_calendar/api/event/v1"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

// toDomain переводит protobuf-сообщение к доменной сущности. Nil-safe:
// отсутствующие поля превращаются в нулевые значения, а не в панику, —
// проверку обязательных полей выполняет прикладной слой.
func toDomain(pb *eventv1.Event) storage.Event {
	if pb == nil {
		return storage.Event{}
	}
	return storage.Event{
		ID:           pb.GetId(),
		Title:        pb.GetTitle(),
		Description:  pb.GetDescription(),
		Start:        timestampValue(pb.GetStart()),
		Duration:     durationValue(pb.GetDuration()),
		UserID:       pb.GetUserId(),
		NotifyBefore: durationValue(pb.GetNotifyBefore()),
	}
}

// fromDomain переводит доменную сущность в protobuf-сообщение.
func fromDomain(event storage.Event) *eventv1.Event {
	return &eventv1.Event{
		Id:           event.ID,
		Title:        event.Title,
		Description:  event.Description,
		Start:        timestamppb.New(event.Start.UTC()),
		Duration:     durationpb.New(event.Duration),
		UserId:       event.UserID,
		NotifyBefore: durationpb.New(event.NotifyBefore),
	}
}

// eventsFromDomain переводит список событий в protobuf-представление.
func eventsFromDomain(events []storage.Event) []*eventv1.Event {
	items := make([]*eventv1.Event, 0, len(events))
	for _, event := range events {
		items = append(items, fromDomain(event))
	}
	return items
}

// timestampValue возвращает время из google.protobuf.Timestamp в UTC.
func timestampValue(ts *timestamppb.Timestamp) time.Time {
	if ts == nil {
		return time.Time{}
	}
	return ts.AsTime().UTC()
}

// durationValue возвращает длительность из google.protobuf.Duration.
func durationValue(d *durationpb.Duration) time.Duration {
	if d == nil {
		return 0
	}
	return d.AsDuration()
}
