package order

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type Handler struct {
	addresses *ShippingAddressService
}

func NewHandler(addresses *ShippingAddressService) *Handler {
	return &Handler{addresses: addresses}
}

func Routes(addresses *ShippingAddressService) httpx.RouterOption {
	handler := NewHandler(addresses)
	return func(router *chi.Mux) {
		router.Put("/checkout/shipping-address", handler.SaveShippingAddress)
	}
}

func (h *Handler) SaveShippingAddress(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}

	var input ShippingAddressInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_ADDRESS", "invalid shipping address")
		return
	}
	address, err := h.addresses.Save(r.Context(), user.ID, input)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidAddress):
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_ADDRESS", "invalid shipping address")
		default:
			httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "shipping address unavailable")
		}
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, address)
}
