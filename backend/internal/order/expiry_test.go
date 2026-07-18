package order

import (
	"context"
	"testing"
	"time"
)

func TestExpiredReservationReleasesStock(t *testing.T) {
	now := time.Now()
	service := NewExpiryService(func() time.Time { return now })
	service.RegisterPendingOrder("order-1", 1)
	service.RegisterReservation(ReservationRecord{
		OrderID:   "order-1",
		StoneID:   101,
		Quantity:  1,
		ExpiresAt: now.Add(-time.Second),
	})

	if released := service.RunExpiryOnce(context.Background()); released != 1 {
		t.Fatalf("released reservations = %d, want 1", released)
	}
	state := service.State("order-1", 101)
	if state.Status != ReservationExpired || state.Reserved != 0 || service.OrderStatus("order-1") != OrderCancelled {
		t.Fatalf("reservation=%+v order=%s, want expired/0/cancelled", state, service.OrderStatus("order-1"))
	}
}

func TestExpiryWorkerAndPaymentSuccessSerialize(t *testing.T) {
	now := time.Now()
	service := NewExpiryService(func() time.Time { return now })
	service.RegisterPendingOrder("order-2", 1)
	service.RegisterReservation(ReservationRecord{OrderID: "order-2", StoneID: 101, Quantity: 1, ExpiresAt: now.Add(time.Second)})

	service.MarkPaid("order-2")
	now = now.Add(2 * time.Second)
	service.RunExpiryOnce(context.Background())
	state := service.State("order-2", 101)
	if service.OrderStatus("order-2") != OrderPaid || state.Status != ReservationConsumed {
		t.Fatalf("reservation=%+v order=%s, want consumed/paid", state, service.OrderStatus("order-2"))
	}
}

func TestLatePaymentAfterExpiryDoesNotReviveOrder(t *testing.T) {
	now := time.Now()
	service := NewExpiryService(func() time.Time { return now })
	service.RegisterPendingOrder("order-3", 1)
	service.RegisterReservation(ReservationRecord{OrderID: "order-3", StoneID: 101, Quantity: 1, ExpiresAt: now.Add(-time.Second)})
	if released := service.RunExpiryOnce(context.Background()); released != 1 {
		t.Fatalf("released reservations = %d, want 1", released)
	}

	service.MarkPaid("order-3")
	if service.OrderStatus("order-3") != OrderCancelled {
		t.Fatalf("order status = %s, want cancelled", service.OrderStatus("order-3"))
	}
	if state := service.State("order-3", 101); state.Status != ReservationExpired {
		t.Fatalf("reservation status = %s, want expired", state.Status)
	}
}

func TestExpiryWorkerRunsEveryMinute(t *testing.T) {
	worker := NewExpiryWorker(nil, 0)
	if worker.Interval() != time.Minute {
		t.Fatalf("worker interval = %s, want 1m", worker.Interval())
	}
}
