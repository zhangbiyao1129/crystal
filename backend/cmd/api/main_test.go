package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/admin"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/catalog"
	"github.com/zhangxiuzi/crystal/backend/internal/fulfillment"
	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
	"github.com/zhangxiuzi/crystal/backend/internal/notification"
	"github.com/zhangxiuzi/crystal/backend/internal/order"
	"github.com/zhangxiuzi/crystal/backend/internal/payment"
)

type routeCatalogRepository struct{}

func (routeCatalogRepository) FindStoneWithActivePrice(context.Context, uuid.UUID) (catalog.Stone, error) {
	return catalog.Stone{}, catalog.ErrStoneNotFound
}

func (routeCatalogRepository) ListActiveStones(context.Context, *uuid.UUID, int) ([]catalog.Stone, error) {
	return []catalog.Stone{}, nil
}

func TestM3RoutesAreMounted(t *testing.T) {
	catalogService := catalog.NewService(routeCatalogRepository{})
	handler := newM3RouterWithServices(catalogService, nil, nil, nil)

	tests := []struct {
		name   string
		method string
		path   string
		status int
	}{
		{name: "public stones", method: http.MethodGet, path: "/stones", status: http.StatusOK},
		{name: "design list", method: http.MethodGet, path: "/designs", status: http.StatusUnauthorized},
		{name: "design create", method: http.MethodPost, path: "/designs", status: http.StatusUnauthorized},
		{name: "design quote", method: http.MethodPost, path: "/designs/0198f2a0-3b2c-7d4e-8f90-123456789abc/quotes", status: http.StatusUnauthorized},
		{name: "cart get", method: http.MethodGet, path: "/cart", status: http.StatusUnauthorized},
		{name: "cart replace", method: http.MethodPut, path: "/cart", status: http.StatusUnauthorized},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
		})
	}
}

func TestM4CheckoutRoutesAreMounted(t *testing.T) {
	catalogService := catalog.NewService(routeCatalogRepository{})
	handler := newM4RouterWithServicesAndMiddleware(catalogService, nil, nil, nil, nil, nil, nil)

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "shipping address", method: http.MethodPut, path: "/checkout/shipping-address"},
		{name: "checkout quote", method: http.MethodPost, path: "/checkout/quote"},
		{name: "payment intent", method: http.MethodPost, path: "/checkout/payment-intent"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
			}
		})
	}
}

func TestM4OrderAttestationAndAdminRoutesAreMounted(t *testing.T) {
	catalogService := catalog.NewService(routeCatalogRepository{})
	handler := newM4RouterWithServicesAndMiddleware(
		catalogService, nil, nil, nil, nil, nil, nil,
		order.OrderRoutes(nil),
		auth.CurrentUserRoute(),
		nativeattestation.Routes(nil),
		fulfillment.Routes(nil),
		payment.RefundRoutes(nil),
		admin.Routes(nil, nil, nil),
		catalog.AdminRoutes(nil),
		order.AdminOrderRoutes(nil),
	)

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "orders", method: http.MethodGet, path: "/orders"},
		{name: "order detail", method: http.MethodGet, path: "/orders/0198f2a0-3b2c-7d4e-8f90-123456789abc"},
		{name: "current user", method: http.MethodGet, path: "/me"},
		{name: "native challenge", method: http.MethodPost, path: "/native/attestations/challenge"},
		{name: "shipment", method: http.MethodPost, path: "/admin/orders/0198f2a0-3b2c-7d4e-8f90-123456789abc/shipments"},
		{name: "refund", method: http.MethodPost, path: "/admin/refunds"},
		{name: "admin users", method: http.MethodGet, path: "/admin/users"},
		{name: "admin orders", method: http.MethodGet, path: "/admin/orders"},
		{name: "admin inventory", method: http.MethodPatch, path: "/admin/inventory/0198f2a0-3b2c-7d4e-8f90-123456789abc"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
			}
		})
	}
}

func TestM5UploadRoutesAreMounted(t *testing.T) {
	catalogService := catalog.NewService(routeCatalogRepository{})
	handler := newM4RouterWithServicesAndMiddleware(
		catalogService, nil, nil, nil, nil, nil, nil,
		notification.UploadRoutes(nil),
		notification.PushTokenRoutes(nil),
		notification.NativeAcceptanceRoutes(nil),
		notification.PushDeliveryRoutes(nil),
	)

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "create upload slot", method: http.MethodPost, path: "/uploads/presign"},
		{name: "complete upload", method: http.MethodPost, path: "/uploads/0198f2a0-3b2c-7d4e-8f90-123456789abc/complete"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
			}
		})
	}
}

func TestM5PushTokenRoutesAreMounted(t *testing.T) {
	catalogService := catalog.NewService(routeCatalogRepository{})
	handler := newM4RouterWithServicesAndMiddleware(
		catalogService, nil, nil, nil, nil, nil, nil,
		notification.PushTokenRoutes(nil),
	)

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "register push token", method: http.MethodPost, path: "/devices/push-tokens"},
		{name: "verify push token", method: http.MethodGet, path: "/devices/push-tokens/verification"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
			}
		})
	}
}

func TestM5NativeAcceptanceAndDeliveryRoutesAreMounted(t *testing.T) {
	catalogService := catalog.NewService(routeCatalogRepository{})
	handler := newM4RouterWithServicesAndMiddleware(
		catalogService, nil, nil, nil, nil, nil, nil,
		notification.NativeAcceptanceRoutes(nil),
		notification.PushDeliveryRoutes(nil),
	)

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "acceptance challenge", method: http.MethodPost, path: "/native/acceptance-attestations/challenge"},
		{name: "acceptance verify", method: http.MethodPost, path: "/native/acceptance-attestations/verify"},
		{name: "login probe", method: http.MethodPost, path: "/native/login-probes"},
		{name: "login probe verification", method: http.MethodGet, path: "/native/login-probes/0198f2a0-3b2c-7d4e-8f90-123456789abc/verification"},
		{name: "flow step", method: http.MethodPost, path: "/native/flow-steps"},
		{name: "flow step verification", method: http.MethodGet, path: "/native/flow-steps/0198f2a0-3b2c-7d4e-8f90-123456789abc/verification"},
		{name: "push confirmation", method: http.MethodPost, path: "/devices/push-deliveries/0198f2a0-3b2c-7d4e-8f90-123456789abc/confirm"},
		{name: "push verification", method: http.MethodGet, path: "/devices/push-deliveries/0198f2a0-3b2c-7d4e-8f90-123456789abc/verification"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
			}
		})
	}
}
