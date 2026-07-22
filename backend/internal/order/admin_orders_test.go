package order

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
)

type fakeAdminOrderQueryOperations struct {
	listCalled bool
	getCalled  bool
}

func (f *fakeAdminOrderQueryOperations) ListAdmin(context.Context, AdminOrderActor, *uuid.UUID, string) (OrderListResponse, error) {
	f.listCalled = true
	return OrderListResponse{
		Items: []OrderResponse{{ID: uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc"), Status: OrderPendingPayment}},
	}, nil
}

func (f *fakeAdminOrderQueryOperations) GetAdmin(context.Context, AdminOrderActor, uuid.UUID) (OrderResponse, error) {
	f.getCalled = true
	return OrderResponse{
		ID:     uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc"),
		Status: OrderPendingPayment,
	}, nil
}

func TestAdminOrderRoutesRequireAdmin(t *testing.T) {
	service := &fakeAdminOrderQueryOperations{}
	handler := auth.RequireRole("admin")(adminOrderHTTPRouter(AdminOrderRoutes(service)))

	req := httptest.NewRequest(http.MethodGet, "/admin/orders", nil)
	req = req.WithContext(auth.WithUserContext(req.Context(), &auth.LocalUser{ID: 1, Role: "operator"}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("operator list status = %d, want 403", rec.Code)
	}
	if service.listCalled {
		t.Fatal("admin order service must not run for non-admin")
	}
}

func TestAdminOrderRoutesListAndGet(t *testing.T) {
	service := &fakeAdminOrderQueryOperations{}
	handler := adminOrderHTTPRouter(AdminOrderRoutes(service))
	user := &auth.LocalUser{ID: 1, Role: "admin"}

	req := httptest.NewRequest(http.MethodGet, "/admin/orders?status=pending_payment", nil)
	req = req.WithContext(auth.WithUserContext(req.Context(), user))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !service.listCalled || !strings.Contains(rec.Body.String(), `"items"`) {
		t.Fatalf("list status=%d body=%s called=%t", rec.Code, rec.Body.String(), service.listCalled)
	}

	req = httptest.NewRequest(http.MethodGet, "/admin/orders/0198f2a0-3b2c-7d4e-8f90-123456789abc", nil)
	req = req.WithContext(auth.WithUserContext(req.Context(), user))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !service.getCalled {
		t.Fatalf("get status=%d body=%s called=%t", rec.Code, rec.Body.String(), service.getCalled)
	}
}

func adminOrderHTTPRouter(option func(*chi.Mux)) http.Handler {
	router := chi.NewRouter()
	option(router)
	return router
}
