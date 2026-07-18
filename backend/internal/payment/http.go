package payment

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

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
				OrderID         string `json:"order_id"`
				PaymentIntentID string `json:"payment_intent_id"`
				RefundID        string `json:"refund_id"`
				StripeRefundID  string `json:"stripe_refund_id"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid webhook event")
		return
	}
	if err := h.service.Process(r.Context(), Event{
		ID: input.ID, Type: input.Type, OrderID: input.Data.Object.OrderID, PaymentIntentID: input.Data.Object.PaymentIntentID,
		RefundID: input.Data.Object.RefundID, StripeRefundID: input.Data.Object.StripeRefundID,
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
	request, err := parseRefundRequest(user.Role, input.OrderID, input.RestoreInventory, input.Reason)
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

func parseRefundRequest(actorRole, orderID string, restoreInventory *bool, reason string) (RefundRequest, error) {
	if restoreInventory == nil {
		return RefundRequest{}, ErrRefundPolicyRequired
	}
	return RefundRequest{
		ActorRole:           actorRole,
		OrderID:             orderID,
		RestoreInventory:    *restoreInventory,
		RestoreInventorySet: true,
		Reason:              reason,
	}, nil
}

func (h *RefundHandler) Retry(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if err := h.service.Retry(r.Context(), chi.URLParam(r, "id"), user.Role); err != nil {
		writeRefundError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, struct {
		Retried bool `json:"retried"`
	}{true})
}

func writeRefundError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrRefundForbidden):
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "admin role required")
	case errors.Is(err, ErrRefundInvalidState), errors.Is(err, ErrRefundNotFull), errors.Is(err, ErrRefundPolicyRequired):
		httpx.WriteErrorCode(w, r, http.StatusConflict, "INVALID_STATE", "refund is not allowed")
	default:
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "refund unavailable")
	}
}
