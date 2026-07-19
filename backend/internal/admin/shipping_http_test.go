package admin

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

type fakeShippingOperations struct {
	called bool
}

func (f *fakeShippingOperations) ReplaceUSRate(context.Context, Actor, ShippingRateInput) (ShippingRate, error) {
	f.called = true
	return ShippingRate{
		ID:   uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc"),
		Name: "Priority", AmountCents: 1200, Country: "US", Active: true,
	}, nil
}

func TestShippingRateReplacementRequiresAdmin(t *testing.T) {
	service := &fakeShippingOperations{}
	handler := auth.RequireRole("admin")(shippingHTTPRouter(ShippingRoutes(service)))
	req := httptest.NewRequest(http.MethodPut, "/admin/shipping-rates/us", strings.NewReader(`{"name":"Priority","amount_cents":1200,"reason":"carrier update"}`))
	req = req.WithContext(auth.WithUserContext(req.Context(), &auth.LocalUser{ID: 1, Role: "operator"}))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("operator replacement status = %d, want 403", rec.Code)
	}
	if service.called {
		t.Fatal("shipping service must not run for non-admin")
	}
}

func shippingHTTPRouter(option func(*chi.Mux)) http.Handler {
	router := chi.NewRouter()
	option(router)
	return router
}
