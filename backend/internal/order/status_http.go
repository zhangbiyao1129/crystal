package order

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type AdminStatusOperations interface {
	Transition(context.Context, AdminStatusActor, uuid.UUID, OrderStatus, string) (AdminStatusTransitionResult, error)
}

func AdminStatusRoutes(service AdminStatusOperations) httpx.RouterOption {
	handler := &AdminStatusHandler{service: service}
	return func(router *chi.Mux) {
		router.Patch("/admin/orders/{id}/status", handler.Transition)
	}
}

type AdminStatusHandler struct {
	service AdminStatusOperations
}

func (h *AdminStatusHandler) Transition(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || orderID.Version() != 7 {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid order id")
		return
	}
	var input struct {
		Status OrderStatus `json:"status"`
		Reason string      `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid order status")
		return
	}
	result, err := h.service.Transition(r.Context(), AdminStatusActor{
		UserID: user.ID,
		Role:   user.Role,
	}, orderID, input.Status, strings.TrimSpace(input.Reason))
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		switch {
		case errors.Is(err, ErrAdminRoleRequired):
			httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "admin role required")
		case errors.Is(err, ErrInvalidAdminTransition):
			httpx.WriteErrorCode(w, r, http.StatusConflict, "INVALID_STATE", "invalid order transition")
		case errors.Is(err, ErrTransitionReason):
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "transition reason is required")
		case errors.Is(err, ErrOrderNotFound):
			httpx.WriteErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "order not found")
		default:
			httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "order transition unavailable")
		}
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}
