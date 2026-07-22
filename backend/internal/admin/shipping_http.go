package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type ShippingOperations interface {
	ReplaceUSRate(context.Context, Actor, ShippingRateInput) (ShippingRate, error)
}

func ShippingRoutes(service ShippingOperations) httpx.RouterOption {
	handler := &ShippingHandler{service: service}
	return func(router *chi.Mux) {
		router.Put("/admin/shipping-rates/us", handler.ReplaceUSRate)
	}
}

type ShippingHandler struct {
	service ShippingOperations
}

func (h *ShippingHandler) ReplaceUSRate(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	var input ShippingRateInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid shipping rate")
		return
	}
	result, err := h.service.ReplaceUSRate(r.Context(), Actor{UserID: user.ID, Role: user.Role}, input)
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		switch {
		case errors.Is(err, ErrAdminRoleRequired):
			httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "admin role required")
		case errors.Is(err, ErrInvalidShippingRate), errors.Is(err, ErrShippingRateReason):
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid shipping rate")
		default:
			httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "shipping rate unavailable")
		}
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}
