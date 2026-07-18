package payment

import (
	"context"
	"errors"
	"testing"
)

func refundFixture(status string, restore bool) *RefundService {
	service := NewRefundService()
	service.RegisterOrder(RefundOrder{ID: "order-1", Status: status, TotalCents: 3125, RestoreInventory: restore, InventoryMode: "finite"})
	return service
}

func TestRefundRequiresAdmin(t *testing.T) {
	service := refundFixture("paid", false)
	if _, err := service.CreateRefund(context.Background(), RefundRequest{ActorRole: "operator", OrderID: "order-1", IdempotencyKey: "refund-key-admin-check", RestoreInventorySet: true}); !errors.Is(err, ErrRefundForbidden) {
		t.Fatalf("operator refund error = %v, want ErrRefundForbidden", err)
	}
}

func TestRefundRequiresInventoryPolicy(t *testing.T) {
	service := refundFixture("paid", true)
	if _, err := service.CreateRefund(context.Background(), RefundRequest{ActorRole: "admin", OrderID: "order-1", IdempotencyKey: "refund-key-policy-check"}); !errors.Is(err, ErrRefundPolicyRequired) {
		t.Fatalf("missing policy error = %v, want ErrRefundPolicyRequired", err)
	}
}

func TestOnlyFullRefundAllowed(t *testing.T) {
	service := refundFixture("paid", false)
	if _, err := service.CreateRefund(context.Background(), RefundRequest{ActorRole: "admin", OrderID: "order-1", IdempotencyKey: "refund-key-full-check", AmountCents: 1, AmountSet: true, RestoreInventorySet: true}); !errors.Is(err, ErrRefundNotFull) {
		t.Fatalf("partial refund error = %v, want ErrRefundNotFull", err)
	}
}

func TestRefundRejectsNonRefundableStates(t *testing.T) {
	service := refundFixture("pending_payment", false)
	if _, err := service.CreateRefund(context.Background(), RefundRequest{ActorRole: "admin", OrderID: "order-1", IdempotencyKey: "refund-key-state-check", RestoreInventorySet: true}); !errors.Is(err, ErrRefundInvalidState) {
		t.Fatalf("pending refund error = %v, want ErrRefundInvalidState", err)
	}
}

func TestRefundSubmittedReconciliation(t *testing.T) {
	service := refundFixture("paid", false)
	refund, err := service.CreateRefund(context.Background(), RefundRequest{ActorRole: "admin", OrderID: "order-1", IdempotencyKey: "refund-key-reconcile", RestoreInventorySet: true})
	if err != nil {
		t.Fatalf("create refund: %v", err)
	}
	if err := service.Reconcile(refund.ID, ProviderUnknown); err != nil {
		t.Fatalf("unknown reconciliation: %v", err)
	}
	if got := service.RefundState(refund.ID).Status; got != RefundSubmitted {
		t.Fatalf("status = %s, want submitted", got)
	}
}

func TestRefundProviderRetryIsIdempotent(t *testing.T) {
	service := refundFixture("paid", false)
	refund, err := service.CreateRefund(context.Background(), RefundRequest{ActorRole: "admin", OrderID: "order-1", IdempotencyKey: "refund-key-retry", RestoreInventorySet: true})
	if err != nil {
		t.Fatalf("create refund: %v", err)
	}
	_ = service.MarkProviderFailed(refund.ID)
	if _, err := service.Retry(context.Background(), refund.ID, "admin"); err != nil {
		t.Fatalf("retry refund: %v", err)
	}
	key := service.ProviderKeys(refund.ID)
	if len(key) != 2 || key[0] != key[1] {
		t.Fatalf("provider keys = %v, want same key", key)
	}
}

func TestSQLRefundReconciliationWithoutProviderIsNoop(t *testing.T) {
	processed, err := RunSQLRefundReconciliationOnce(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("reconciliation without provider: %v", err)
	}
	if processed != 0 {
		t.Fatalf("processed = %d, want 0 without provider", processed)
	}
}
