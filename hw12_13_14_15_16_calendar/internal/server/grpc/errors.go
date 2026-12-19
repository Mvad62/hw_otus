package internalgrpc

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

// metadataUserID — ключ metadata, которым клиент может передать идентификатор
// пользователя вместо поля в теле запроса (см. ТЗ).
const metadataUserID = "x-user-id"

// toGRPCError отображает доменную ошибку на статус gRPC:
//
//	ErrInvalidEvent -> InvalidArgument, ErrNotFound -> NotFound,
//	ErrDateBusy     -> AlreadyExists,   ErrAlreadyExists -> AlreadyExists,
//	всё прочее      -> Internal.
//
// Сообщение внутренней ошибки клиенту не отдаём — оно остаётся в логах сервера.
func toGRPCError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, storage.ErrInvalidEvent):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, storage.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, storage.ErrDateBusy), errors.Is(err, storage.ErrAlreadyExists):
		return status.Error(codes.AlreadyExists, err.Error())
	default:
		return status.Error(codes.Internal, "internal error")
	}
}

// invalidArg — ошибка некорректного запроса, приведённая к статусу
// InvalidArgument. Используется для полей, которые сервер проверяет сам
// (например, отсутствующее сообщение события).
func invalidArg(format string, args ...any) error {
	err := fmt.Errorf("%w: %s", storage.ErrInvalidEvent, fmt.Sprintf(format, args...))
	return toGRPCError(err)
}

// userID возвращает идентификатор пользователя: сначала из поля запроса,
// затем из metadata по ключу x-user-id.
func userID(ctx context.Context, fromRequest string) string {
	if fromRequest != "" {
		return fromRequest
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	values := md.Get(metadataUserID)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
