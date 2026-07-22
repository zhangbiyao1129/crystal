package payment

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type WebhookHandler struct {
	service WebhookProcessor
	secret  string
	now     func() int64
}

func NewWebhookHandler(service WebhookProcessor, secret string, now func() int64) *WebhookHandler {
	if now == nil {
		now = CurrentUnix
	}
	return &WebhookHandler{service: service, secret: secret, now: now}
}

func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_SIGNATURE", "invalid webhook body")
		return
	}
	if err := VerifySignature(body, r.Header.Get("Stripe-Signature"), h.secret, h.now()); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_SIGNATURE", "invalid webhook signature")
		return
	}
	var input struct {
		ID   string    `json:"id"`
		Type EventType `json:"type"`
		Data struct {
			Object struct {
				ID              string            `json:"id"`
				OrderID         string            `json:"order_id"`
				PaymentIntentID string            `json:"payment_intent_id"`
				PaymentIntent   string            `json:"payment_intent"`
				RefundID        string            `json:"refund_id"`
				StripeRefundID  string            `json:"stripe_refund_id"`
				Status          string            `json:"status"`
				Metadata        map[string]string `json:"metadata"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid webhook event")
		return
	}
	object := input.Data.Object
	paymentIntentID := object.PaymentIntentID
	if paymentIntentID == "" {
		paymentIntentID = object.ID
	}
	if paymentIntentID == "" {
		paymentIntentID = object.PaymentIntent
	}
	orderID := object.OrderID
	if orderID == "" {
		orderID = object.Metadata["order_id"]
	}
	refundID := object.RefundID
	if refundID == "" {
		refundID = object.Metadata["refund_id"]
	}
	stripeRefundID := object.StripeRefundID
	if stripeRefundID == "" && (input.Type == EventRefundSucceeded || input.Type == EventRefundFailed || input.Type == EventType("refund.updated") || input.Type == EventType("charge.refunded")) {
		stripeRefundID = object.ID
	}
	taxTransactionID := object.Metadata["tax_transaction_id"]
	taxRefundTransactionID := object.Metadata["tax_refund_transaction_id"]
	eventType := input.Type
	if input.Type == EventType("refund.updated") {
		switch object.Status {
		case ProviderSucceeded:
			eventType = EventRefundSucceeded
		case ProviderFailed:
			eventType = EventRefundFailed
		}
	}
	if input.Type == EventType("charge.refunded") {
		eventType = EventRefundSucceeded
	}
	if err := h.service.Process(r.Context(), Event{
		ID: input.ID, Type: eventType, OrderID: orderID, PaymentIntentID: paymentIntentID,
		RefundID: refundID, StripeRefundID: stripeRefundID,
		StripeTaxTransactionID: taxTransactionID, StripeTaxRefundTransactionID: taxRefundTransactionID,
		RawPayload: append([]byte(nil), body...),
	}); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "webhook processing failed")
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, struct {
		Received bool `json:"received"`
	}{true})
}

type WebhookProcessor interface {
	Process(context.Context, Event) error
}

type RefundHandler struct {
	service RefundOperations
}

func NewRefundHandler(service RefundOperations) *RefundHandler {
	return &RefundHandler{service: service}
}

func RefundRoutes(service RefundOperations) httpx.RouterOption {
	handler := NewRefundHandler(service)
	return func(router *chi.Mux) {
		router.Post("/admin/refunds", handler.Create)
		router.Post("/admin/refunds/{id}/retry", handler.Retry)
	}
}

func (h *RefundHandler) Create(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	var input struct {
		OrderID          string `json:"order_id"`
		RestoreInventory *bool  `json:"restore_inventory"`
		Reason           string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid refund")
		return
	}
	request, err := parseRefundRequest(user.ID, user.Role, input.OrderID, input.RestoreInventory, input.Reason, r.Header.Get("Idempotency-Key"))
	if err != nil {
		writeRefundError(w, r, err)
		return
	}
	refund, err := h.service.CreateRefund(r.Context(), request)
	if err != nil {
		writeRefundError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusCreated, refund)
}

func parseRefundRequest(actorUserID int64, actorRole, orderID string, restoreInventory *bool, reason, idempotencyKey string) (RefundRequest, error) {
	if restoreInventory == nil {
		return RefundRequest{}, ErrRefundPolicyRequired
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if len(idempotencyKey) < 16 || len(idempotencyKey) > 128 {
		return RefundRequest{}, ErrRefundIdempotencyRequired
	}
	return RefundRequest{
		ActorUserID:         actorUserID,
		ActorRole:           actorRole,
		OrderID:             orderID,
		RestoreInventory:    *restoreInventory,
		RestoreInventorySet: true,
		Reason:              reason,
		IdempotencyKey:      idempotencyKey,
	}, nil
}

func (h *RefundHandler) Retry(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || strings.TrimSpace(input.Reason) == "" {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "refund retry reason is required")
		return
	}
	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(idempotencyKey) < 16 || len(idempotencyKey) > 128 {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	refund, err := h.service.Retry(r.Context(), chi.URLParam(r, "id"), user.Role, idempotencyKey, input.Reason, strconv.FormatInt(user.ID, 10))
	if err != nil {
		writeRefundError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, refund)
}

func writeRefundError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrRefundForbidden):
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "admin role required")
	case errors.Is(err, ErrRefundInvalidState), errors.Is(err, ErrRefundNotFull), errors.Is(err, ErrRefundPolicyRequired):
		httpx.WriteErrorCode(w, r, http.StatusConflict, "INVALID_STATE", "refund is not allowed")
	case errors.Is(err, ErrRefundIdempotencyRequired):
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
	case errors.Is(err, ErrRefundIdempotencyConflict):
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key conflict")
	default:
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "refund unavailable")
	}
}
