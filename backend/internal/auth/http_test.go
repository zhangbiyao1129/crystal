package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

func TestCurrentUserRouteReturnsAuthenticatedUser(t *testing.T) {
	handler := httpxRouter(CurrentUserRoute())
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req = req.WithContext(WithUserContext(req.Context(), &LocalUser{
		PublicID: "0198f2a0-3b2c-7d4e-8f90-123456789abc",
		Email:    "customer@example.test",
		Role:     "customer",
	}))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, expected := range []string{
		`"id":"0198f2a0-3b2c-7d4e-8f90-123456789abc"`,
		`"email":"customer@example.test"`,
		`"role":"customer"`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("body = %s, missing %s", body, expected)
		}
	}
}

func TestCurrentUserRouteRequiresAuthentication(t *testing.T) {
	handler := httpxRouter(CurrentUserRoute())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/me", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func httpxRouter(option httpx.RouterOption) http.Handler {
	return httpx.NewRouter(option)
}

func TestCurrentUserRouteContextIsRequestScoped(t *testing.T) {
	ctx := context.Background()
	if _, ok := UserFromContext(ctx); ok {
		t.Fatal("background context must not contain a user")
	}
}
