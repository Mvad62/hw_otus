package internalgrpc

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	eventv1 "github.com/fixme_my_friend/hw12_13_14_15_calendar/api/event/v1"
)

// eventService — реализация eventv1.EventServiceServer. Она только переводит
// protobuf-сообщения в домен и обратно: вся бизнес-логика живёт в Application,
// а ошибки маппятся в статусы функцией toGRPCError.
type eventService struct {
	eventv1.UnimplementedEventServiceServer
	app Application
}

// CreateEvent создаёт событие; сгенерированный сервером id возвращается в
// ответе. Если событие пришло без user_id, берём его из metadata x-user-id.
func (s *eventService) CreateEvent(
	ctx context.Context,
	req *eventv1.CreateEventRequest,
) (*eventv1.CreateEventResponse, error) {
	if req.GetEvent() == nil {
		return nil, invalidArg("event is required")
	}
	if err := validateEventProto(req.GetEvent()); err != nil {
		return nil, err
	}

	event := toDomain(req.GetEvent())
	event.UserID = userID(ctx, event.UserID)

	created, err := s.app.CreateEvent(ctx, event)
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &eventv1.CreateEventResponse{Event: fromDomain(created)}, nil
}

// UpdateEvent заменяет событие с указанным id.
func (s *eventService) UpdateEvent(
	ctx context.Context,
	req *eventv1.UpdateEventRequest,
) (*eventv1.UpdateEventResponse, error) {
	pbEvent := req.GetEvent()
	if pbEvent == nil {
		return nil, invalidArg("event is required")
	}
	if err := validateEventProto(pbEvent); err != nil {
		return nil, err
	}

	event := toDomain(pbEvent)
	event.UserID = userID(ctx, event.UserID)
	if event.ID == "" {
		return nil, invalidArg("event.id is required")
	}

	if err := s.app.UpdateEvent(ctx, event); err != nil {
		return nil, toGRPCError(err)
	}
	return &eventv1.UpdateEventResponse{Event: fromDomain(event)}, nil
}

// DeleteEvent удаляет событие по id.
func (s *eventService) DeleteEvent(
	ctx context.Context,
	req *eventv1.DeleteEventRequest,
) (*eventv1.DeleteEventResponse, error) {
	if req.GetId() == "" {
		return nil, invalidArg("id is required")
	}

	if err := s.app.DeleteEvent(ctx, req.GetId()); err != nil {
		return nil, toGRPCError(err)
	}
	return &eventv1.DeleteEventResponse{}, nil
}

// GetEvent возвращает одно событие по id.
func (s *eventService) GetEvent(
	ctx context.Context,
	req *eventv1.GetEventRequest,
) (*eventv1.GetEventResponse, error) {
	if req.GetId() == "" {
		return nil, invalidArg("id is required")
	}

	event, err := s.app.GetEvent(ctx, req.GetId())
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &eventv1.GetEventResponse{Event: fromDomain(event)}, nil
}

// ListEvents возвращает события пользователя, пересекающиеся с [from, to).
func (s *eventService) ListEvents(
	ctx context.Context,
	req *eventv1.ListEventsRequest,
) (*eventv1.ListEventsResponse, error) {
	from, err := timestampArgument(req.GetFrom(), "from")
	if err != nil {
		return nil, err
	}
	to, err := timestampArgument(req.GetTo(), "to")
	if err != nil {
		return nil, err
	}

	events, err := s.app.ListEvents(ctx, userID(ctx, req.GetUserId()), from, to)
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &eventv1.ListEventsResponse{Events: eventsFromDomain(events)}, nil
}

// ListEventsByDay возвращает события на сутки, содержащие date.
func (s *eventService) ListEventsByDay(
	ctx context.Context,
	req *eventv1.ListEventsByDayRequest,
) (*eventv1.ListEventsByDayResponse, error) {
	day, err := timestampArgument(req.GetDate(), "date")
	if err != nil {
		return nil, err
	}

	events, err := s.app.ListEventsForDay(ctx, userID(ctx, req.GetUserId()), day)
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &eventv1.ListEventsByDayResponse{Events: eventsFromDomain(events)}, nil
}

// ListEventsByWeek возвращает события на неделю (пн–вс), содержащую date.
func (s *eventService) ListEventsByWeek(
	ctx context.Context,
	req *eventv1.ListEventsByWeekRequest,
) (*eventv1.ListEventsByWeekResponse, error) {
	day, err := timestampArgument(req.GetDate(), "date")
	if err != nil {
		return nil, err
	}

	events, err := s.app.ListEventsForWeek(ctx, userID(ctx, req.GetUserId()), day)
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &eventv1.ListEventsByWeekResponse{Events: eventsFromDomain(events)}, nil
}

// ListEventsByMonth возвращает события на календарный месяц, содержащий date.
func (s *eventService) ListEventsByMonth(
	ctx context.Context,
	req *eventv1.ListEventsByMonthRequest,
) (*eventv1.ListEventsByMonthResponse, error) {
	day, err := timestampArgument(req.GetDate(), "date")
	if err != nil {
		return nil, err
	}

	events, err := s.app.ListEventsForMonth(ctx, userID(ctx, req.GetUserId()), day)
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &eventv1.ListEventsByMonthResponse{Events: eventsFromDomain(events)}, nil
}

// timestampArgument проверяет обязательное поле времени: отсутствие timestamp
// в protobuf — законное значение, поэтому оно превращается в InvalidArgument.
func timestampArgument(ts *timestamppb.Timestamp, name string) (time.Time, error) {
	if ts == nil {
		return time.Time{}, invalidArg("%s is required", name)
	}
	if err := ts.CheckValid(); err != nil {
		return time.Time{}, invalidArg("%s is invalid: %v", name, err)
	}
	return timestampValue(ts), nil
}

// validateEventProto проверяет значения типов google.protobuf.Timestamp и
// google.protobuf.Duration до преобразования их в time.Time/time.Duration.
// Это предотвращает передачу в домен невалидных или нормализованных значений.
func validateEventProto(pbEvent *eventv1.Event) error {
	if pbEvent.GetStart() != nil {
		if err := pbEvent.GetStart().CheckValid(); err != nil {
			return invalidArg("event.start is invalid: %v", err)
		}
	}
	if pbEvent.GetDuration() != nil {
		if err := pbEvent.GetDuration().CheckValid(); err != nil {
			return invalidArg("event.duration is invalid: %v", err)
		}
	}
	if pbEvent.GetNotifyBefore() != nil {
		if err := pbEvent.GetNotifyBefore().CheckValid(); err != nil {
			return invalidArg("event.notify_before is invalid: %v", err)
		}
	}
	return nil
}
