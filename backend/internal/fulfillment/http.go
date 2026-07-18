package fulfillment

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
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
		router.Post("/admin/orders/{id}/shipments", handler.CreateShipment)
	}
}

func (h *Handler) CreateShipment(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Carrier        string `json:"carrier"`
		TrackingNumber string `json:"tracking_number"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid shipment")
		return
	}
	shipment, err := h.service.CreateShipment(r.Context(), Actor{Role: RoleAdmin}, chi.URLParam(r, "id"), input.Carrier, input.TrackingNumber)
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "INVALID_STATE", "shipment unavailable")
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusCreated, shipment)
}
