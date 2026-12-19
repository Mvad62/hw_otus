package internalgrpc

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

func TestToGRPCErrorMapping(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want codes.Code
	}{
		{"валидация", storage.ErrInvalidEvent, codes.InvalidArgument},
		{"обёрнутая валидация", fmt.Errorf("bad title: %w", storage.ErrInvalidEvent), codes.InvalidArgument},
		{"нет события", storage.ErrNotFound, codes.NotFound},
		{"занято время", storage.ErrDateBusy, codes.AlreadyExists},
		{"занятый id", storage.ErrAlreadyExists, codes.AlreadyExists},
		{"обёрнутый занятый id", fmt.Errorf("id %q is taken: %w", "x", storage.ErrAlreadyExists), codes.AlreadyExists},
		{"сбой инфраструктуры", errors.New("disk on fire"), codes.Internal},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := toGRPCError(tc.err)
			if status.Code(got) != tc.want {
				t.Fatalf("code = %v, want %v", status.Code(got), tc.want)
			}
		})
	}
}

func TestToGRPCErrorSpecialCases(t *testing.T) {
	if toGRPCError(nil) != nil {
		t.Fatal("nil error must stay nil")
	}

	// Внутренние детали не должны уходить клиенту.
	secret := errors.New("connection refused by db-01:5432")
	got := status.Convert(toGRPCError(secret))
	if got.Message() != "internal error" {
		t.Fatalf("message = %q, want the neutral one", got.Message())
	}

	// Ошибки клиента, наоборот, полезны: текст домена сохраняется.
	clientErr := status.Convert(toGRPCError(fmt.Errorf("%w: title is required", storage.ErrInvalidEvent)))
	if clientErr.Message() != "invalid event: title is required" {
		t.Fatalf("message = %q", clientErr.Message())
	}
}

func TestInvalidArg(t *testing.T) {
	got := status.Convert(invalidArg("%s is required", "date"))
	if got.Code() != codes.InvalidArgument {
		t.Fatalf("code = %v, want InvalidArgument", got.Code())
	}
	if got.Message() != "invalid event: date is required" {
		t.Fatalf("message = %q", got.Message())
	}
}

func TestUserIDResolution(t *testing.T) {
	withMD := metadata.NewIncomingContext(context.Background(),
		metadata.New(map[string]string{metadataUserID: "meta-user"}))
	emptyCtx := context.Background()

	if got := userID(withMD, "from-request"); got != "from-request" {
		t.Errorf("request value must win, got %q", got)
	}
	if got := userID(withMD, ""); got != "meta-user" {
		t.Errorf("metadata fallback = %q, want meta-user", got)
	}
	if got := userID(emptyCtx, ""); got != "" {
		t.Errorf("no metadata, no field = %q, want empty", got)
	}

	// Повторяющийся ключ: берём первое значение.
	dup := metadata.NewIncomingContext(context.Background(), metadata.MD{
		metadataUserID: []string{"первый", "второй"},
	})
	if got := userID(dup, ""); got != "первый" {
		t.Errorf("first metadata value = %q, want первый", got)
	}
}
