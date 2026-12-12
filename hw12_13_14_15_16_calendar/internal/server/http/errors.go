package internalhttp

import (
	"errors"
	"net/http"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
)

// headerUserID — заголовок, которым клиент может передать идентификатор
// пользователя вместо поля в теле или параметра строки запроса (см. ТЗ).
const headerUserID = "X-User-Id"

// httpStatus отображает доменную ошибку на код HTTP-ответа.
//
//	ErrInvalidEvent  -> 400, ErrNotFound -> 404,
//	ErrDateBusy      -> 409, ErrAlreadyExists -> 409,
//	всё прочее       -> 500 (детали наружу не отдаём).
func httpStatus(err error) int {
	switch {
	case errors.Is(err, storage.ErrInvalidEvent):
		return http.StatusBadRequest
	case errors.Is(err, storage.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, storage.ErrDateBusy), errors.Is(err, storage.ErrAlreadyExists):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// writeDomainError — единая точка обработки ошибок домена: логирует её с
// уровнем, соответствующим статусу, и пишет клиенту JSON с описанием.
func (s *Server) writeDomainError(w http.ResponseWriter, op string, err error) {
	status := httpStatus(err)
	if status >= http.StatusInternalServerError {
		s.logger.Error(op+" failed", "status", status, "err", err)
		// Внутренние детали не должны утекать клиенту.
		writeError(w, s.logger, status, "internal server error")
		return
	}
	s.logger.Warn(op+" rejected", "status", status, "err", err)
	writeError(w, s.logger, status, err.Error())
}
