package order

import "testing"

func TestAdminOrderTransitionAllowsProductionAndDelivery(t *testing.T) {
	tests := []struct {
		name string
		from OrderStatus
		to   OrderStatus
	}{
		{name: "paid to production", from: OrderPaid, to: OrderInProduction},
		{name: "shipped to delivered", from: OrderShipped, to: OrderDelivered},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateAdminTransition(test.from, test.to); err != nil {
				t.Fatalf("ValidateAdminTransition(%q, %q) = %v, want nil", test.from, test.to, err)
			}
		})
	}
}

func TestAdminOrderTransitionRejectsIllegalStates(t *testing.T) {
	tests := []struct {
		name string
		from OrderStatus
		to   OrderStatus
	}{
		{name: "pending payment to production", from: OrderPendingPayment, to: OrderInProduction},
		{name: "production to delivered", from: OrderInProduction, to: OrderDelivered},
		{name: "delivered to production", from: OrderDelivered, to: OrderInProduction},
		{name: "shipped to production", from: OrderShipped, to: OrderInProduction},
		{name: "same state", from: OrderPaid, to: OrderPaid},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateAdminTransition(test.from, test.to); err == nil {
				t.Fatalf("ValidateAdminTransition(%q, %q) = nil, want error", test.from, test.to)
			}
		})
	}
}
