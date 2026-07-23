package design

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
		router.Get("/designs", handler.List)
		router.Post("/designs", handler.Create)
		router.Get("/designs/{id}", handler.Get)
		router.Patch("/designs/{id}", handler.Update)
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if _, err := httpx.ReadIdempotencyKey(r); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	var webInput WebDesignInput
	if err := json.NewDecoder(r.Body).Decode(&webInput); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_DESIGN", "invalid design")
		return
	}
	input, err := h.service.NormalizeWebInput(r.Context(), webInput)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	design, err := h.service.Create(r.Context(), user.ID, input)
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusCreated, design)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	var cursor *uuid.UUID
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed.Version() != 7 {
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_CURSOR", "invalid cursor")
			return
		}
		cursor = &parsed
	}
	designs, err := h.service.List(r.Context(), user.ID, cursor)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, struct {
		Items      []Design `json:"items"`
		NextCursor *string  `json:"next_cursor"`
	}{Items: designs, NextCursor: designListNextCursor(designs)})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	publicID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || publicID.Version() != 7 {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid design id")
		return
	}
	design, err := h.service.Get(r.Context(), user.ID, publicID)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, design)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if _, err := httpx.ReadIdempotencyKey(r); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	publicID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || publicID.Version() != 7 {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid design id")
		return
	}
	var webInput WebDesignInput
	if err := json.NewDecoder(r.Body).Decode(&webInput); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_DESIGN", "invalid design")
		return
	}
	input, err := h.service.NormalizeWebInput(r.Context(), webInput)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	design, err := h.service.Update(r.Context(), user.ID, publicID, input)
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, design)
}

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidDesign):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_DESIGN", "invalid design")
	case errors.Is(err, ErrStoneUnavailable):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_DESIGN", "stone is unavailable")
	case errors.Is(err, ErrDesignNotFound):
		httpx.WriteErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "design not found")
	default:
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "design unavailable")
	}
}
