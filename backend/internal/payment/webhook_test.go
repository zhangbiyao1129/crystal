package payment

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func webhookFixture() *WebhookService {
	service := NewWebhookService()
	service.RegisterOrder("order-1", "pi-1", 1)
	return service
}

func TestPaymentSucceededMarksOrderPaidAndConsumesInventoryOnce(t *testing.T) {
	service := webhookFixture()
	if err := service.Handle(Event{ID: "evt-success-1", Type: EventSucceeded, OrderID: "order-1", PaymentIntentID: "pi-1"}); err != nil {
		t.Fatalf("handle success: %v", err)
	}
	if err := service.Handle(Event{ID: "evt-success-1", Type: EventSucceeded, OrderID: "order-1", PaymentIntentID: "pi-1"}); err != nil {
		t.Fatalf("handle duplicate success: %v", err)
	}
	state := service.OrderState("order-1")
	if state.Status != OrderPaid || state.Reserved != 0 || state.Consumed != 1 {
		t.Fatalf("state = %+v, want paid/reserved=0/consumed=1", state)
	}
}

func TestPaymentFailedKeepsReservationForRetry(t *testing.T) {
	service := webhookFixture()
	if err := service.Handle(Event{ID: "evt-failed-1", Type: EventFailed, OrderID: "order-1", PaymentIntentID: "pi-1"}); err != nil {
		t.Fatalf("handle failed payment: %v", err)
	}
	state := service.OrderState("order-1")
	if state.Status != OrderPendingPayment || state.Reserved != 1 || state.PaymentStatus != PaymentFailed {
		t.Fatalf("state = %+v, want pending/payment_failed/reserved=1", state)
	}
}

func TestPaymentFailedThenSucceededCompletesOrder(t *testing.T) {
	service := webhookFixture()
	_ = service.Handle(Event{ID: "evt-failed-2", Type: EventFailed, OrderID: "order-1", PaymentIntentID: "pi-1"})
	if err := service.Handle(Event{ID: "evt-success-2", Type: EventSucceeded, OrderID: "order-1", PaymentIntentID: "pi-1"}); err != nil {
		t.Fatalf("handle later success: %v", err)
	}
	state := service.OrderState("order-1")
	if state.Status != OrderPaid || state.PaymentStatus != PaymentSucceeded || state.Consumed != 1 {
		t.Fatalf("state = %+v, want paid/succeeded/consumed=1", state)
	}
}

func TestPaymentCanceledReleasesReservation(t *testing.T) {
	service := webhookFixture()
	if err := service.Handle(Event{ID: "evt-cancel-1", Type: EventCanceled, OrderID: "order-1", PaymentIntentID: "pi-1"}); err != nil {
		t.Fatalf("handle canceled payment: %v", err)
	}
	state := service.OrderState("order-1")
	if state.Status != OrderCancelled || state.Reserved != 0 || state.PaymentStatus != PaymentCanceled {
		t.Fatalf("state = %+v, want cancelled/canceled/reserved=0", state)
	}
}

func TestLateFailureDoesNotUndoPaidOrder(t *testing.T) {
	service := webhookFixture()
	_ = service.Handle(Event{ID: "evt-success-before-failure", Type: EventSucceeded, OrderID: "order-1", PaymentIntentID: "pi-1"})
	if err := service.Handle(Event{ID: "evt-failed-after-paid", Type: EventFailed, OrderID: "order-1", PaymentIntentID: "pi-1"}); err != nil {
		t.Fatalf("handle late failure: %v", err)
	}
	state := service.OrderState("order-1")
	if state.Status != OrderPaid || state.PaymentStatus != PaymentSucceeded || state.Consumed != 1 {
		t.Fatalf("state = %+v, want paid/succeeded/consumed=1", state)
	}
}

func TestCanceledThenLateSucceededQueuesAutomaticRefund(t *testing.T) {
	service := webhookFixture()
	_ = service.Handle(Event{ID: "evt-cancel-2", Type: EventCanceled, OrderID: "order-1", PaymentIntentID: "pi-1"})
	if err := service.Handle(Event{ID: "evt-success-late", Type: EventSucceeded, OrderID: "order-1", PaymentIntentID: "pi-1"}); err != nil {
		t.Fatalf("handle late success: %v", err)
	}
	state := service.OrderState("order-1")
	if state.Status != OrderCancelled || !state.RefundQueued || state.Consumed != 0 {
		t.Fatalf("state = %+v, want cancelled/refund queued/no consumption", state)
	}
}

func TestDifferentSuccessEventIDsHaveNoDuplicateSideEffect(t *testing.T) {
	service := webhookFixture()
	_ = service.Handle(Event{ID: "evt-success-3", Type: EventSucceeded, OrderID: "order-1", PaymentIntentID: "pi-1"})
	_ = service.Handle(Event{ID: "evt-success-4", Type: EventSucceeded, OrderID: "order-1", PaymentIntentID: "pi-1"})
	state := service.OrderState("order-1")
	if state.Consumed != 1 || service.EventCount() != 2 {
		t.Fatalf("state=%+v events=%d, want one consumption and two recorded events", state, service.EventCount())
	}
}

func TestDuplicateWebhookHasNoSideEffect(t *testing.T) {
	service := webhookFixture()
	event := Event{ID: "evt-duplicate", Type: EventCanceled, OrderID: "order-1", PaymentIntentID: "pi-1"}
	_ = service.Handle(event)
	_ = service.Handle(event)
	state := service.OrderState("order-1")
	if state.ReleaseCount != 1 {
		t.Fatalf("release count = %d, want 1", state.ReleaseCount)
	}
}

func TestFailedWebhookTransactionCanRetry(t *testing.T) {
	service := webhookFixture()
	service.FailNextTransaction()
	event := Event{ID: "evt-retry", Type: EventSucceeded, OrderID: "order-1", PaymentIntentID: "pi-1"}
	if err := service.Handle(event); err == nil {
		t.Fatal("first webhook unexpectedly committed")
	}
	if err := service.Handle(event); err != nil {
		t.Fatalf("retry webhook: %v", err)
	}
	if state := service.OrderState("order-1"); state.Status != OrderPaid {
		t.Fatalf("status = %s, want paid", state.Status)
	}
}

func TestExistingWebhookEventOnlyShortCircuitsAfterProcessing(t *testing.T) {
	if !webhookEventShouldProcess(nil) {
		t.Fatal("unprocessed webhook event must be retriable")
	}
	processedAt := time.Now()
	if webhookEventShouldProcess(&processedAt) {
		t.Fatal("processed webhook event must short-circuit")
	}
}

func TestStripeSignatureUsesRawBody(t *testing.T) {
	body := []byte(`{"id":"evt_1","type":"payment_intent.succeeded"}`)
	header := SignBody(body, "whsec_test", 100)
	if err := VerifySignature(body, header, "whsec_test", 100); err != nil {
		t.Fatalf("verify raw signature: %v", err)
	}
	if err := VerifySignature([]byte(`{"type":"payment_intent.succeeded","id":"evt_1"}`), header, "whsec_test", 100); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("rewritten body error = %v, want ErrInvalidSignature", err)
	}
}

func TestStripeSignatureAcceptsAnyValidV1Signature(t *testing.T) {
	body := []byte(`{"id":"evt_1","type":"payment_intent.succeeded"}`)
	valid := SignBody(body, "whsec_test", 100)
	_, signature, _ := strings.Cut(valid, "v1=")
	header := fmt.Sprintf("t=100, v1=%s, v1=invalid", signature)

	if err := VerifySignature(body, header, "whsec_test", 100); err != nil {
		t.Fatalf("verify rotated signature header: %v", err)
	}
}
