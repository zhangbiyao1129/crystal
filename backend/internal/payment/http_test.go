package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type captureWebhookProcessor struct {
	event Event
}

func (p *captureWebhookProcessor) Process(_ context.Context, event Event) error {
	p.event = event
	return nil
}

func TestWebhookHandlerParsesRefundIdentifiers(t *testing.T) {
	processor := &captureWebhookProcessor{}
	handler := NewWebhookHandler(processor, "whsec_test", func() int64 { return 100 })
	body := []byte(`{"id":"evt_refund_1","type":"refund.succeeded","data":{"object":{"refund_id":"refund-1","stripe_refund_id":"re_1"}}}`)

	request := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", bytes.NewReader(body))
	request.Header.Set("Stripe-Signature", SignBody(body, "whsec_test", 100))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if processor.event.RefundID != "refund-1" || processor.event.StripeRefundID != "re_1" {
		t.Fatalf("event = %+v, want refund identifiers", processor.event)
	}
}

func TestWebhookHandlerParsesStandardStripePaymentIntent(t *testing.T) {
	processor := &captureWebhookProcessor{}
	handler := NewWebhookHandler(processor, "whsec_test", func() int64 { return 100 })
	body := []byte(`{"id":"evt_payment_1","type":"payment_intent.succeeded","data":{"object":{"id":"pi_1","metadata":{"order_id":"order-1"}}}}`)

	request := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", bytes.NewReader(body))
	request.Header.Set("Stripe-Signature", SignBody(body, "whsec_test", 100))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if processor.event.PaymentIntentID != "pi_1" || processor.event.OrderID != "order-1" {
		t.Fatalf("event = %+v, want standard Stripe payment intent identifiers", processor.event)
	}
}

func TestParseRefundRequestRequiresExplicitInventoryPolicy(t *testing.T) {
	var missing struct {
		OrderID          string `json:"order_id"`
		RestoreInventory *bool  `json:"restore_inventory"`
		Reason           string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(`{"order_id":"order-1","reason":"customer request"}`), &missing); err != nil {
		t.Fatalf("decode missing policy: %v", err)
	}
	if _, err := parseRefundRequest(7, "admin", missing.OrderID, missing.RestoreInventory, missing.Reason, "refund-key-policy-1"); err != ErrRefundPolicyRequired {
		t.Fatalf("missing policy error = %v, want ErrRefundPolicyRequired", err)
	}

	restore := false
	request, err := parseRefundRequest(7, "admin", missing.OrderID, &restore, missing.Reason, "refund-key-policy-2")
	if err != nil {
		t.Fatalf("explicit false policy: %v", err)
	}
	if request.RestoreInventory || !request.RestoreInventorySet {
		t.Fatalf("request = %+v, want explicit false policy", request)
	}
	if request.IdempotencyKey != "refund-key-policy-2" || request.ActorUserID != 7 {
		t.Fatalf("request = %+v, want actor and idempotency key", request)
	}
}
