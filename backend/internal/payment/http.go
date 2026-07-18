package payment

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type WebhookHandler struct {
	service *WebhookService
	secret  string
	now     func() int64
}

func NewWebhookHandler(service *WebhookService, secret string, now func() int64) *WebhookHandler {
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
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid webhook event")
		return
	}
	if err := h.service.Handle(Event{
		ID: input.ID, Type: input.Type, OrderID: input.Data.Object.OrderID, PaymentIntentID: input.Data.Object.PaymentIntentID,
	}); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "webhook processing failed")
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, struct {
		Received bool `json:"received"`
	}{true})
}
