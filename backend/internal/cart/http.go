package cart

import (
	"encoding/json"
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
		router.Get("/cart", handler.Get)
		router.Put("/cart", handler.Replace)
	}
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	cart, err := h.service.Get(r.Context(), user.ID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, cart)
}

func (h *Handler) Replace(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if _, err := httpx.ReadIdempotencyKey(r); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	var input struct {
		QuoteIDs []string `json:"quote_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid cart")
		return
	}
	quoteIDs := make([]uuid.UUID, len(input.QuoteIDs))
	for index, raw := range input.QuoteIDs {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid quote id")
			return
		}
		quoteIDs[index] = parsed
	}
	cart, err := h.service.Replace(r.Context(), user.ID, quoteIDs)
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		h.writeError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, cart)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidCart):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid cart")
	case errors.Is(err, ErrQuoteExpired):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "QUOTE_EXPIRED", "quote expired")
	case errors.Is(err, ErrQuoteNotOwned), errors.Is(err, ErrCartNotFound):
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "cart is not owned")
	default:
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "cart unavailable")
	}
}
