package fulfillment

import (
	"context"
	"errors"
	"testing"
)

func TestShipmentOwnership(t *testing.T) {
	service := NewService()
	service.RegisterOrder("order-1", 7, StatusInProduction)

	shipment, err := service.CreateShipment(context.Background(), Actor{UserID: 99, Role: RoleOperator}, "order-1", "UPS", "1Z999")
	if err != nil {
		t.Fatalf("create shipment: %v", err)
	}
	if _, err := service.GetShipment(context.Background(), 7, "order-1"); err != nil {
		t.Fatalf("owner read shipment: %v", err)
	}
	if _, err := service.GetShipment(context.Background(), 8, "order-1"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("other user error = %v, want ErrForbidden", err)
	}
	if shipment.OrderID != "order-1" || shipment.TrackingNumber != "1Z999" {
		t.Fatalf("shipment = %+v, want order and tracking", shipment)
	}
}
