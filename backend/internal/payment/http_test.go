package payment

import (
	"bytes"
	"context"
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
