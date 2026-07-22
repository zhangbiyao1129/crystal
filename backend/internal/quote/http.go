package quote

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func Routes(service *Service) httpx.RouterOption {
	handler := NewHandler(service)
	return func(router *chi.Mux) {
		router.Post("/designs/{id}/quotes", handler.CreateDesignQuote)
	}
}

func (h *Handler) CreateDesignQuote(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if _, err := httpx.ReadIdempotencyKey(r); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	designID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || designID.Version() != 7 {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid design id")
		return
	}
	quote, err := h.service.CreateDesignQuote(r.Context(), user.ID, designID)
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		switch {
		case errors.Is(err, ErrDesignUnavailable):
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "OUT_OF_STOCK", "design is unavailable")
		case errors.Is(err, ErrInvalidQuote):
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "OUT_OF_STOCK", "design quote is invalid")
		default:
			httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "quote unavailable")
		}
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusCreated, quote)
}
