package internalgrpc

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventv1 "github.com/fixme_my_friend/hw12_13_14_15_calendar/api/event/v1"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/app"
	memorystorage "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage/memory"
)

// testLogger — логгер, собирающий записи в памяти: тесты проверяют и то, что
// сервер пишет в лог (интерцептор, отказы валидации).
type testLogger struct {
	mu      sync.Mutex
	records []string
}

func (l *testLogger) Debug(msg string, args ...any) { l.add("debug", msg, args...) }
func (l *testLogger) Info(msg string, args ...any)  { l.add("info", msg, args...) }
func (l *testLogger) Warn(msg string, args ...any)  { l.add("warn", msg, args...) }
func (l *testLogger) Error(msg string, args ...any) { l.add("error", msg, args...) }

func (l *testLogger) add(level, msg string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, fmt.Sprintf("%s %s %v", level, msg, args))
}

// has возвращает true, если подстрока встречается хотя бы в одной записи.
func (l *testLogger) has(substr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, rec := range l.records {
		if strings.Contains(rec, substr) {
			return true
		}
	}
	return false
}

// newTestClient поднимает настоящий gRPC-сервер на bufconn поверх реального
// приложения и in-memory хранилища: тест проходит весь путь
// клиент -> интерцептор -> сервис -> app -> storage.
func newTestClient(t *testing.T) (eventv1.EventServiceClient, *testLogger) {
	t.Helper()

	logg := &testLogger{}
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(grpc.UnaryInterceptor(loggingUnaryInterceptor(logg)))
	eventv1.RegisterEventServiceServer(srv, &eventService{app: app.New(logg, memorystorage.New())})

	go func() {
		if err := srv.Serve(lis); err != nil && !strings.Contains(err.Error(), "closed") {
			t.Errorf("serve: %v", err)
		}
	}()

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	t.Cleanup(func() {
		srv.Stop()
		if err := conn.Close(); err != nil {
			t.Errorf("close connection: %v", err)
		}
	})

	return eventv1.NewEventServiceClient(conn), logg
}

// at — время в UTC для таблиц тестов.
func at(year int, month time.Month, day, hour int) time.Time {
	return time.Date(year, month, day, hour, 0, 0, 0, time.UTC)
}

// pbEvent — сообщение Event для отправки на сервер.
func pbEvent(userID, title string, start time.Time, duration time.Duration) *eventv1.Event {
	return &eventv1.Event{
		Title:        title,
		Start:        timestamppb.New(start),
		Duration:     durationpb.New(duration),
		UserId:       userID,
		NotifyBefore: durationpb.New(10 * time.Minute),
	}
}

// codeOf возвращает код статуса ошибки RPC; nil означает успешный ответ.
func codeOf(t *testing.T, err error) codes.Code {
	t.Helper()
	if err == nil {
		return codes.OK
	}
	return status.Code(err)
}

// createEvent создаёт событие и возвращает id, назначенный сервером.
func createEvent(t *testing.T, client eventv1.EventServiceClient, userID, title string, start time.Time) string {
	t.Helper()

	resp, err := client.CreateEvent(context.Background(), &eventv1.CreateEventRequest{
		Event: pbEvent(userID, title, start, time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateEvent(%s): %v", title, err)
	}
	if resp.GetEvent().GetId() == "" {
		t.Fatal("server must assign an id")
	}
	return resp.GetEvent().GetId()
}

func TestCreateGetUpdateDelete(t *testing.T) {
	client, logg := newTestClient(t)
	ctx := context.Background()
	start := at(2026, time.May, 1, 10)

	id := createEvent(t, client, "u1", "встреча", start)

	got, err := client.GetEvent(ctx, &eventv1.GetEventRequest{Id: id})
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	event := got.GetEvent()
	if event.GetTitle() != "встреча" || event.GetUserId() != "u1" {
		t.Fatalf("GetEvent = %+v", event)
	}
	if d := event.GetDuration().AsDuration(); d != time.Hour {
		t.Fatalf("duration = %v, want 1h", d)
	}
	if n := event.GetNotifyBefore().AsDuration(); n != 10*time.Minute {
		t.Fatalf("notify_before = %v, want 10m", n)
	}

	updated, err := client.UpdateEvent(ctx, &eventv1.UpdateEventRequest{
		Event: &eventv1.Event{
			Id:       id,
			Title:    "перенесённая",
			Start:    timestamppb.New(start.Add(2 * time.Hour)),
			Duration: durationpb.New(30 * time.Minute),
			UserId:   "u1",
		},
	})
	if err != nil {
		t.Fatalf("UpdateEvent: %v", err)
	}
	if updated.GetEvent().GetTitle() != "перенесённая" {
		t.Fatalf("update response = %+v", updated.GetEvent())
	}

	if _, err := client.DeleteEvent(ctx, &eventv1.DeleteEventRequest{Id: id}); err != nil {
		t.Fatalf("DeleteEvent: %v", err)
	}
	_, err = client.GetEvent(ctx, &eventv1.GetEventRequest{Id: id})
	if codeOf(t, err) != codes.NotFound {
		t.Fatalf("GetEvent after delete code = %v, want NotFound", codeOf(t, err))
	}
	if !logg.has("event deleted") {
		t.Error("the application must log the deletion")
	}
}

// TestStatusCodesForBadRequests проверяет, что ошибки домена и неверные
// аргументы превращаются в правильные коды статуса, а не в Unknown.
func TestStatusCodesForBadRequests(t *testing.T) {
	client, logg := newTestClient(t)
	ctx := context.Background()

	// Занятое время: второе событие на тот же интервал даст конфликт.
	createEvent(t, client, "u1", "занято", at(2026, time.May, 1, 10))
	// Занятый id: событие другого пользователя на другое время.
	takenID := createEvent(t, client, "u2", "занятый id", at(2026, time.May, 5, 10))

	tests := []struct {
		name string
		call func() error
		want codes.Code
	}{
		{"create с невалидным timestamp", func() error {
			_, err := client.CreateEvent(ctx, &eventv1.CreateEventRequest{
				Event: &eventv1.Event{
					Title:    "невалидное время",
					UserId:   "u1",
					Start:    &timestamppb.Timestamp{Seconds: 253402300800},
					Duration: durationpb.New(time.Minute),
				},
			})
			return err
		}, codes.InvalidArgument},
		{"create с невалидной duration", func() error {
			_, err := client.CreateEvent(ctx, &eventv1.CreateEventRequest{
				Event: &eventv1.Event{
					Title:    "невалидная длительность",
					UserId:   "u1",
					Start:    timestamppb.New(at(2026, time.May, 2, 10)),
					Duration: &durationpb.Duration{Seconds: 315576000001},
				},
			})
			return err
		}, codes.InvalidArgument},
		{"create без сообщения события", func() error {
			_, err := client.CreateEvent(ctx, &eventv1.CreateEventRequest{})
			return err
		}, codes.InvalidArgument},
		{"create без заголовка", func() error {
			_, err := client.CreateEvent(ctx, &eventv1.CreateEventRequest{
				Event: &eventv1.Event{UserId: "u2", Start: timestamppb.New(at(2026, time.May, 2, 10)), Duration: durationpb.New(time.Minute)},
			})
			return err
		}, codes.InvalidArgument},
		{"create без пользователя", func() error {
			_, err := client.CreateEvent(ctx, &eventv1.CreateEventRequest{
				Event: &eventv1.Event{Title: "чье", Start: timestamppb.New(at(2026, time.May, 3, 10)), Duration: durationpb.New(time.Minute)},
			})
			return err
		}, codes.InvalidArgument},
		{"create на занятое время", func() error {
			_, err := client.CreateEvent(ctx, &eventv1.CreateEventRequest{
				Event: pbEvent("u1", "конфликт", at(2026, time.May, 1, 10), 30*time.Minute),
			})
			return err
		}, codes.AlreadyExists},
		{"create с занятым id", func() error {
			event := pbEvent("u3", "перезапись", at(2026, time.May, 6, 10), time.Hour)
			event.Id = takenID
			_, err := client.CreateEvent(ctx, &eventv1.CreateEventRequest{Event: event})
			return err
		}, codes.AlreadyExists},
		{"update без id", func() error {
			_, err := client.UpdateEvent(ctx, &eventv1.UpdateEventRequest{
				Event: pbEvent("u1", "новое", at(2027, time.January, 1, 10), time.Hour),
			})
			return err
		}, codes.InvalidArgument},
		{"update неизвестного id", func() error {
			event := pbEvent("u1", "новое", at(2027, time.January, 1, 10), time.Hour)
			event.Id = "нет-такого"
			_, err := client.UpdateEvent(ctx, &eventv1.UpdateEventRequest{Event: event})
			return err
		}, codes.NotFound},
		{"get с пустым id", func() error {
			_, err := client.GetEvent(ctx, &eventv1.GetEventRequest{})
			return err
		}, codes.InvalidArgument},
		{"get неизвестного id", func() error {
			_, err := client.GetEvent(ctx, &eventv1.GetEventRequest{Id: "нет-такого"})
			return err
		}, codes.NotFound},
		{"delete пустого id", func() error {
			_, err := client.DeleteEvent(ctx, &eventv1.DeleteEventRequest{})
			return err
		}, codes.InvalidArgument},
		{"delete неизвестного id", func() error {
			_, err := client.DeleteEvent(ctx, &eventv1.DeleteEventRequest{Id: "нет-такого"})
			return err
		}, codes.NotFound},
		{"list без пользователя", func() error {
			_, err := client.ListEvents(ctx, &eventv1.ListEventsRequest{
				From: timestamppb.New(at(2026, time.May, 1, 0)),
				To:   timestamppb.New(at(2026, time.May, 2, 0)),
			})
			return err
		}, codes.InvalidArgument},
		{"list без границ", func() error {
			_, err := client.ListEvents(ctx, &eventv1.ListEventsRequest{UserId: "u1"})
			return err
		}, codes.InvalidArgument},
		{"list с невалидным timestamp", func() error {
			_, err := client.ListEvents(ctx, &eventv1.ListEventsRequest{
				UserId: "u1",
				From:   &timestamppb.Timestamp{Seconds: 253402300800},
				To:     timestamppb.New(at(2026, time.May, 2, 0)),
			})
			return err
		}, codes.InvalidArgument},
		{"list с пустым интервалом", func() error {
			_, err := client.ListEvents(ctx, &eventv1.ListEventsRequest{
				UserId: "u1",
				From:   timestamppb.New(at(2026, time.May, 2, 0)),
				To:     timestamppb.New(at(2026, time.May, 1, 0)),
			})
			return err
		}, codes.InvalidArgument},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); codeOf(t, err) != tc.want {
				t.Fatalf("code = %v (err = %v), want %v", codeOf(t, err), err, tc.want)
			}
		})
	}

	if !logg.has("grpc_request") {
		t.Error("every RPC must be logged by the interceptor")
	}
}

// TestListMethods проверяет диапазон и методы «день / неделя / месяц».
func TestListMethods(t *testing.T) {
	client, _ := newTestClient(t)
	ctx := context.Background()

	seed := []time.Time{
		at(2026, time.January, 1, 9),   // четверг
		at(2026, time.January, 4, 9),   // воскресенье той же недели
		at(2026, time.January, 5, 9),   // понедельник следующей
		at(2026, time.January, 31, 23), // конец месяца, переходит в февраль
	}
	for i, start := range seed {
		_, err := client.CreateEvent(ctx, &eventv1.CreateEventRequest{
			Event: pbEvent("u1", fmt.Sprintf("событие-%d", i), start, time.Hour),
		})
		if err != nil {
			t.Fatalf("seed CreateEvent: %v", err)
		}
	}

	tests := []struct {
		name string
		call func() ([]*eventv1.Event, error)
		want []string
	}{
		{
			name: "диапазон",
			call: func() ([]*eventv1.Event, error) {
				resp, err := client.ListEvents(ctx, &eventv1.ListEventsRequest{
					UserId: "u1",
					From:   timestamppb.New(at(2026, time.January, 1, 0)),
					To:     timestamppb.New(at(2026, time.January, 5, 0)),
				})
				return resp.GetEvents(), err
			},
			want: []string{"событие-0", "событие-1"},
		},
		{
			name: "день",
			call: func() ([]*eventv1.Event, error) {
				resp, err := client.ListEventsByDay(ctx, &eventv1.ListEventsByDayRequest{
					UserId: "u1",
					Date:   timestamppb.New(at(2026, time.January, 1, 15)),
				})
				return resp.GetEvents(), err
			},
			want: []string{"событие-0"},
		},
		{
			name: "неделя",
			call: func() ([]*eventv1.Event, error) {
				resp, err := client.ListEventsByWeek(ctx, &eventv1.ListEventsByWeekRequest{
					UserId: "u1",
					Date:   timestamppb.New(at(2026, time.January, 2, 0)),
				})
				return resp.GetEvents(), err
			},
			want: []string{"событие-0", "событие-1"},
		},
		{
			name: "месяц",
			call: func() ([]*eventv1.Event, error) {
				resp, err := client.ListEventsByMonth(ctx, &eventv1.ListEventsByMonthRequest{
					UserId: "u1",
					Date:   timestamppb.New(at(2026, time.January, 31, 12)),
				})
				return resp.GetEvents(), err
			},
			want: []string{"событие-0", "событие-1", "событие-2", "событие-3"},
		},
		{
			name: "пустой месяц отдаёт пустой список",
			call: func() ([]*eventv1.Event, error) {
				resp, err := client.ListEventsByMonth(ctx, &eventv1.ListEventsByMonthRequest{
					UserId: "u1",
					Date:   timestamppb.New(at(2026, time.March, 10, 0)),
				})
				return resp.GetEvents(), err
			},
			want: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			events, err := tc.call()
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			if got := titlesOf(events); !equalTitles(got, tc.want) {
				t.Fatalf("titles = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestListMethodsRequireDate проверяет, что обязательный параметр date не
// молча подменяется «сегодняшним» днём.
func TestListMethodsRequireDate(t *testing.T) {
	client, _ := newTestClient(t)
	ctx := context.Background()

	tests := []struct {
		name string
		call func() error
	}{
		{"day", func() error {
			_, err := client.ListEventsByDay(ctx, &eventv1.ListEventsByDayRequest{UserId: "u1"})
			return err
		}},
		{"week", func() error {
			_, err := client.ListEventsByWeek(ctx, &eventv1.ListEventsByWeekRequest{UserId: "u1"})
			return err
		}},
		{"month", func() error {
			_, err := client.ListEventsByMonth(ctx, &eventv1.ListEventsByMonthRequest{UserId: "u1"})
			return err
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); codeOf(t, err) != codes.InvalidArgument {
				t.Fatalf("code = %v (err = %v), want InvalidArgument", codeOf(t, err), err)
			}
		})
	}
}

// TestUserIDFromMetadata проверяет ТЗ: идентификатор пользователя можно
// передать metadata x-user-id, а поле запроса имеет приоритет.
func TestUserIDFromMetadata(t *testing.T) {
	client, _ := newTestClient(t)
	ctx := metadata.NewOutgoingContext(context.Background(),
		metadata.New(map[string]string{metadataUserID: "meta-user"}))

	id := createEvent(t, client, "meta-user", "из metadata", at(2026, time.May, 3, 10))

	// Поле запроса пустое — используется metadata.
	resp, err := client.ListEventsByDay(ctx, &eventv1.ListEventsByDayRequest{
		Date: timestamppb.New(at(2026, time.May, 3, 12)),
	})
	if err != nil {
		t.Fatalf("ListEventsByDay: %v", err)
	}
	if got := titlesOf(resp.GetEvents()); len(got) != 1 || got[0] != "из metadata" {
		t.Fatalf("events = %v, want one event from metadata user", got)
	}

	// Явное поле перебивает metadata: у другого пользователя событий нет.
	other, err := client.ListEventsByDay(ctx, &eventv1.ListEventsByDayRequest{
		UserId: "другой",
		Date:   timestamppb.New(at(2026, time.May, 3, 12)),
	})
	if err != nil {
		t.Fatalf("ListEventsByDay with explicit user: %v", err)
	}
	if len(other.GetEvents()) != 0 {
		t.Fatalf("events = %v, want none", titlesOf(other.GetEvents()))
	}

	// Создание тоже может брать пользователя из metadata.
	created, err := client.CreateEvent(ctx, &eventv1.CreateEventRequest{
		Event: pbEvent("", "без пользователя в сообщении", at(2026, time.May, 4, 10), time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateEvent with metadata user: %v", err)
	}
	if created.GetEvent().GetUserId() != "meta-user" || created.GetEvent().GetId() == "" {
		t.Fatalf("created = %+v", created.GetEvent())
	}
	if _, err := client.DeleteEvent(ctx, &eventv1.DeleteEventRequest{Id: id}); err != nil {
		t.Fatalf("DeleteEvent: %v", err)
	}
}

// titlesOf — заголовки событий для сообщений об ошибках и сравнения списков.
func titlesOf(events []*eventv1.Event) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.GetTitle())
	}
	return out
}

// equalTitles сравнивает два списка заголовков по порядку.
func equalTitles(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
