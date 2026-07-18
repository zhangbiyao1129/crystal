package order

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type Handler struct {
	addresses *ShippingAddressService
	checkout  CheckoutOperations
}

type checkoutQuoteResponse struct {
	ID               uuid.UUID        `json:"id"`
	Kind             string           `json:"kind"`
	CheckoutQuoteID  uuid.UUID        `json:"checkout_quote_id"`
	SourceQuoteIDs   []uuid.UUID      `json:"source_quote_ids"`
	ExpiresAt        time.Time        `json:"expires_at"`
	SubtotalCents    int64            `json:"subtotal_cents"`
	ShippingCents    int64            `json:"shipping_cents"`
	TaxCents         int64            `json:"tax_cents"`
	TotalCents       int64            `json:"total_cents"`
	Currency         string           `json:"currency"`
	TaxCalculationID string           `json:"tax_calculation_id"`
	TaxBreakdown     map[string]int64 `json:"tax_breakdown"`
}

func NewHandler(addresses *ShippingAddressService) *Handler {
	return &Handler{addresses: addresses}
}

func NewCheckoutHandler(addresses *ShippingAddressService, checkout CheckoutOperations) *Handler {
	return &Handler{addresses: addresses, checkout: checkout}
}

func Routes(addresses *ShippingAddressService) httpx.RouterOption {
	return ShippingAddressRoutes(addresses)
}

func ShippingAddressRoutes(addresses *ShippingAddressService) httpx.RouterOption {
	handler := NewHandler(addresses)
	return func(router *chi.Mux) {
		router.Put("/checkout/shipping-address", handler.SaveShippingAddress)
	}
}

func CheckoutActionRoutes(checkout CheckoutOperations) httpx.RouterOption {
	handler := NewCheckoutHandler(nil, checkout)
	return func(router *chi.Mux) {
		router.Post("/checkout/quote", handler.RepriceCheckout)
		router.Post("/checkout/payment-intent", handler.CreatePaymentIntent)
	}
}

func CheckoutRoutes(addresses *ShippingAddressService, checkout CheckoutOperations) httpx.RouterOption {
	addressRoutes := ShippingAddressRoutes(addresses)
	checkoutRoutes := CheckoutActionRoutes(checkout)
	return func(router *chi.Mux) {
		addressRoutes(router)
		checkoutRoutes(router)
	}
}

func (h *Handler) SaveShippingAddress(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if _, err := httpx.ReadIdempotencyKey(r); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}

	var input ShippingAddressInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_ADDRESS", "invalid shipping address")
		return
	}
	address, err := h.addresses.Save(r.Context(), user.ID, input)
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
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

func (h *Handler) RepriceCheckout(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	idempotencyKey, err := httpx.ReadIdempotencyKey(r)
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	var input struct {
		CartID    uuid.UUID `json:"cart_id"`
		AddressID uuid.UUID `json:"shipping_address_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid checkout quote")
		return
	}
	quote, err := h.checkout.RepriceCheckout(r.Context(), CheckoutQuoteRequest{
		UserID:         user.ID,
		CartID:         input.CartID,
		AddressID:      input.AddressID,
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		writeCheckoutError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, newCheckoutQuoteResponse(quote))
}

func newCheckoutQuoteResponse(quote CheckoutQuote) checkoutQuoteResponse {
	return checkoutQuoteResponse{
		ID:               quote.ID,
		Kind:             "checkout",
		CheckoutQuoteID:  quote.ID,
		SourceQuoteIDs:   append([]uuid.UUID(nil), quote.SourceQuoteIDs...),
		ExpiresAt:        quote.ExpiresAt,
		SubtotalCents:    quote.SubtotalCents,
		ShippingCents:    quote.ShippingCents,
		TaxCents:         quote.TaxCents,
		TotalCents:       quote.TotalCents,
		Currency:         quote.Currency,
		TaxCalculationID: quote.TaxCalculationID,
		TaxBreakdown:     copyTaxBreakdown(quote.TaxBreakdown),
	}
}

func (h *Handler) CreatePaymentIntent(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	idempotencyKey, err := httpx.ReadIdempotencyKey(r)
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	var input struct {
		CartID          uuid.UUID `json:"cart_id"`
		AddressID       uuid.UUID `json:"shipping_address_id"`
		CheckoutQuoteID uuid.UUID `json:"checkout_quote_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid payment intent")
		return
	}
	native, err := nativeAssociationFromHeaders(r)
	if err != nil {
		writeCheckoutError(w, r, err)
		return
	}
	if native != nil {
		native.UserID = user.ID
	}
	response, err := h.checkout.CreatePaymentIntent(r.Context(), PaymentIntentRequest{
		UserID:         user.ID,
		CartID:         input.CartID,
		AddressID:      input.AddressID,
		QuoteID:        input.CheckoutQuoteID,
		IdempotencyKey: idempotencyKey,
		Native:         native,
	})
	if err != nil {
		writeCheckoutError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusCreated, response)
}

func nativeAssociationFromHeaders(r *http.Request) (*NativeAssociation, error) {
	buildID := r.Header.Get("X-Native-Build-Id")
	platform := r.Header.Get("X-Native-Platform")
	deviceIDHash := r.Header.Get("X-Native-Device-Id-SHA256")
	physical := r.Header.Get("X-Native-Is-Physical")
	attestation := r.Header.Get("X-Native-Attestation")
	present := buildID != "" || platform != "" || deviceIDHash != "" || physical != "" || attestation != ""
	if !present {
		return nil, nil
	}
	if buildID == "" || platform == "" || deviceIDHash == "" || physical != "true" || attestation == "" {
		return nil, fmt.Errorf("%w: incomplete native association", ErrNativeAssociationForbidden)
	}
	return &NativeAssociation{
		BuildID:          buildID,
		Platform:         platform,
		DeviceIDHash:     deviceIDHash,
		Physical:         true,
		AttestationToken: attestation,
	}, nil
}

func nativeReadAssociationFromHeaders(r *http.Request) (*NativeAssociation, error) {
	buildID := r.Header.Get("X-Native-Build-Id")
	platform := r.Header.Get("X-Native-Platform")
	deviceIDHash := r.Header.Get("X-Native-Device-Id-SHA256")
	physical := r.Header.Get("X-Native-Is-Physical")
	present := buildID != "" || platform != "" || deviceIDHash != "" || physical != ""
	if !present {
		return nil, nil
	}
	if buildID == "" || platform == "" || deviceIDHash == "" || physical != "true" {
		return nil, fmt.Errorf("%w: incomplete native association", ErrNativeAssociationForbidden)
	}
	return &NativeAssociation{
		BuildID:      buildID,
		Platform:     platform,
		DeviceIDHash: deviceIDHash,
		Physical:     true,
	}, nil
}

func writeCheckoutError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrCartEmpty):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "CART_EMPTY", "cart is empty")
	case errors.Is(err, ErrAddressRequired):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "ADDRESS_REQUIRED", "shipping address is required")
	case errors.Is(err, ErrTaxUnavailable):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "TAX_UNAVAILABLE", "tax provider unavailable")
	case errors.Is(err, ErrIdempotencyConflict):
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key conflict")
	case errors.Is(err, ErrNativeAssociationForbidden):
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "native association rejected")
	case errors.Is(err, ErrQuoteExpired):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "QUOTE_EXPIRED", "checkout quote expired")
	case errors.Is(err, ErrPaymentProviderUnavailable):
		httpx.WriteErrorCode(w, r, http.StatusServiceUnavailable, "PAYMENT_PROVIDER_UNAVAILABLE", "payment provider unavailable")
	default:
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid checkout request")
	}
}
