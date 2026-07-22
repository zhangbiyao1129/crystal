package catalog

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func Routes(service *Service) httpx.RouterOption {
	return httpx.Mount(http.MethodGet, "/stones", http.HandlerFunc(NewHandler(service).List))
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	var cursor *uuid.UUID
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed.Version() != 7 {
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_CURSOR", "invalid cursor")
			return
		}
		cursor = &parsed
	}

	stones, err := h.service.ActiveStones(r.Context(), cursor, 50)
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "catalog unavailable")
		return
	}

	var nextCursor *string
	if len(stones) == 50 {
		value := stones[len(stones)-1].PublicID.String()
		nextCursor = &value
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, struct {
		Items      []Stone `json:"items"`
		NextCursor *string `json:"next_cursor"`
	}{Items: stones, NextCursor: nextCursor})
}
