package catalog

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

type fakeAdminCatalogOperations struct {
	createCalled bool
}

func (f *fakeAdminCatalogOperations) CreateStone(context.Context, AdminActor, StoneInput) (Stone, error) {
	f.createCalled = true
	return Stone{
		PublicID: uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc"),
		SKU:      "m5-stone", Name: "M5 Stone", Active: true, InventoryMode: "finite",
		Currency: "USD", UnitPriceCents: 2500,
	}, nil
}

func (f *fakeAdminCatalogOperations) UpdateStone(context.Context, AdminActor, uuid.UUID, StoneInput) (Stone, error) {
	return Stone{}, nil
}

func (f *fakeAdminCatalogOperations) ListAdminStones(context.Context, AdminActor, *uuid.UUID, int) (StoneListResponse, error) {
	return StoneListResponse{}, nil
}

func TestAdminStoneCreateRequiresAdmin(t *testing.T) {
	service := &fakeAdminCatalogOperations{}
	handler := auth.RequireRole("admin")(catalogHTTPRouter(AdminRoutes(service)))
	req := httptest.NewRequest(http.MethodPost, "/admin/stones", strings.NewReader(`{"sku":"m5-stone","name":"M5 Stone","inventory_mode":"finite","unit_price_cents":2500,"active":true,"image_file_id":"0198f2a0-3b2c-7d4e-8f90-123456789abc"}`))
	req = req.WithContext(auth.WithUserContext(req.Context(), &auth.LocalUser{ID: 1, Role: "operator"}))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("operator create status = %d, want 403", rec.Code)
	}
	if service.createCalled {
		t.Fatal("catalog service must not run for non-admin")
	}
}

func TestAdminStoneCreateReturnsStone(t *testing.T) {
	service := &fakeAdminCatalogOperations{}
	handler := catalogHTTPRouter(AdminRoutes(service))
	req := httptest.NewRequest(http.MethodPost, "/admin/stones", strings.NewReader(`{"sku":"m5-stone","name":"M5 Stone","inventory_mode":"finite","unit_price_cents":2500,"active":true,"image_file_id":"0198f2a0-3b2c-7d4e-8f90-123456789abc"}`))
	req = req.WithContext(auth.WithUserContext(req.Context(), &auth.LocalUser{ID: 1, Role: "admin"}))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin create status = %d, want 201", rec.Code)
	}
	if !service.createCalled || !strings.Contains(rec.Body.String(), `"sku":"m5-stone"`) {
		t.Fatalf("create response = %s, service_called=%t", rec.Body.String(), service.createCalled)
	}
}

func catalogHTTPRouter(option func(*chi.Mux)) http.Handler {
	router := chi.NewRouter()
	option(router)
	return router
}
