package catalog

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

type AdminCatalogOperations interface {
	CreateStone(context.Context, AdminActor, StoneInput) (Stone, error)
	UpdateStone(context.Context, AdminActor, uuid.UUID, StoneInput) (Stone, error)
	ListAdminStones(context.Context, AdminActor, *uuid.UUID, int) (StoneListResponse, error)
	AdjustInventory(context.Context, AdminActor, uuid.UUID, int, string) (Inventory, error)
}

func AdminRoutes(service AdminCatalogOperations) httpx.RouterOption {
	handler := &AdminHandler{service: service}
	return func(router *chi.Mux) {
		router.Get("/admin/stones", handler.List)
		router.Post("/admin/stones", handler.Create)
		router.Patch("/admin/stones/{id}", handler.Update)
		router.Patch("/admin/inventory/{stone_id}", handler.AdjustInventory)
	}
}

type AdminHandler struct {
	service AdminCatalogOperations
}

func (h *AdminHandler) List(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	var cursor *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("cursor")); raw != "" {
		parsed, err := parseUUIDv7(raw)
		if err != nil {
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_CURSOR", "invalid stone cursor")
			return
		}
		cursor = &parsed
	}
	result, err := h.service.ListAdminStones(r.Context(), AdminActor{UserID: user.ID, Role: user.Role}, cursor, 50)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}

func (h *AdminHandler) Create(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	var input StoneInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid stone")
		return
	}
	result, err := h.service.CreateStone(r.Context(), AdminActor{UserID: user.ID, Role: user.Role}, input)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusCreated, result)
}

func (h *AdminHandler) Update(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	stoneID, err := parseUUIDv7(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid stone id")
		return
	}
	var input StoneInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid stone")
		return
	}
	result, err := h.service.UpdateStone(r.Context(), AdminActor{UserID: user.ID, Role: user.Role}, stoneID, input)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}

func (h *AdminHandler) AdjustInventory(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	stoneID, err := parseUUIDv7(chi.URLParam(r, "stone_id"))
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid stone id")
		return
	}
	var input struct {
		OnHand int    `json:"on_hand"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid inventory")
		return
	}
	result, err := h.service.AdjustInventory(r.Context(), AdminActor{
		UserID: user.ID,
		Role:   user.Role,
	}, stoneID, input.OnHand, strings.TrimSpace(input.Reason))
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}

func (h *AdminHandler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	if httpx.WriteIdempotencyConflict(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, ErrCatalogAdminRoleRequired):
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "admin role required")
	case errors.Is(err, ErrInvalidStoneInput), errors.Is(err, ErrImageFileNotReady), errors.Is(err, ErrInvalidInventory):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid stone")
	case errors.Is(err, ErrStoneNotFound), errors.Is(err, ErrInventoryNotFound):
		httpx.WriteErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "stone not found")
	default:
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "catalog unavailable")
	}
}

func parseUUIDv7(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil || id.Version() != 7 {
		return uuid.Nil, errors.New("invalid uuid v7")
	}
	return id, nil
}
