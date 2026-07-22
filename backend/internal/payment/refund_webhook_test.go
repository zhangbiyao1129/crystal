package payment

import (
	"context"
	"testing"
)

func TestDuplicateRefundWebhookRestoresInventoryOnce(t *testing.T) {
	service := refundFixture("paid", true)
	refund, _ := service.CreateRefund(context.Background(), RefundRequest{ActorRole: "admin", OrderID: "order-1", IdempotencyKey: "refund-key-webhook-1", RestoreInventory: true, RestoreInventorySet: true})
	event := RefundEvent{ID: "refund-event-1", RefundID: refund.ID, StripeRefundID: "re_1", Succeeded: true}
	_ = service.HandleRefundEvent(event)
	_ = service.HandleRefundEvent(event)
	if service.InventoryRestoreCount(refund.ID) != 1 {
		t.Fatalf("inventory restore count = %d, want 1", service.InventoryRestoreCount(refund.ID))
	}
}

func TestDifferentRefundEventIDsForSameStripeRefundHaveNoSideEffect(t *testing.T) {
	service := refundFixture("paid", true)
	refund, _ := service.CreateRefund(context.Background(), RefundRequest{ActorRole: "admin", OrderID: "order-1", IdempotencyKey: "refund-key-webhook-2", RestoreInventory: true, RestoreInventorySet: true})
	_ = service.HandleRefundEvent(RefundEvent{ID: "refund-event-2", RefundID: refund.ID, StripeRefundID: "re_2", Succeeded: true})
	_ = service.HandleRefundEvent(RefundEvent{ID: "refund-event-3", RefundID: refund.ID, StripeRefundID: "re_2", Succeeded: true})
	if service.InventoryRestoreCount(refund.ID) != 1 || service.TaxTransactionCount(refund.ID) != 1 {
		t.Fatalf("inventory=%d tax=%d, want one each", service.InventoryRestoreCount(refund.ID), service.TaxTransactionCount(refund.ID))
	}
}

func TestRefundCreatesTaxTransaction(t *testing.T) {
	service := refundFixture("paid", false)
	refund, _ := service.CreateRefund(context.Background(), RefundRequest{ActorRole: "admin", OrderID: "order-1", IdempotencyKey: "refund-key-webhook-3", RestoreInventorySet: true})
	_ = service.HandleRefundEvent(RefundEvent{ID: "refund-event-4", RefundID: refund.ID, StripeRefundID: "re_4", Succeeded: true})
	if service.TaxTransactionCount(refund.ID) != 1 || service.RefundState(refund.ID).Status != RefundSucceeded {
		t.Fatalf("tax=%d state=%s, want tax once and succeeded", service.TaxTransactionCount(refund.ID), service.RefundState(refund.ID).Status)
	}
}

func TestRefundSuccessFailureSuccessHasOneSideEffect(t *testing.T) {
	service := refundFixture("paid", true)
	refund, _ := service.CreateRefund(context.Background(), RefundRequest{
		ActorRole: "admin", OrderID: "order-1", IdempotencyKey: "refund-key-webhook-4", RestoreInventory: true, RestoreInventorySet: true,
	})
	_ = service.HandleRefundEvent(RefundEvent{ID: "refund-event-5", RefundID: refund.ID, StripeRefundID: "re_5", Succeeded: true})
	_ = service.HandleRefundEvent(RefundEvent{ID: "refund-event-6", RefundID: refund.ID, StripeRefundID: "re_5", Succeeded: false})
	_ = service.HandleRefundEvent(RefundEvent{ID: "refund-event-7", RefundID: refund.ID, StripeRefundID: "re_5", Succeeded: true})
	if state := service.RefundState(refund.ID); state.Status != RefundSucceeded {
		t.Fatalf("refund status = %s, want succeeded", state.Status)
	}
	if service.InventoryRestoreCount(refund.ID) != 1 || service.TaxTransactionCount(refund.ID) != 1 {
		t.Fatalf("inventory=%d tax=%d, want one each", service.InventoryRestoreCount(refund.ID), service.TaxTransactionCount(refund.ID))
	}
}
