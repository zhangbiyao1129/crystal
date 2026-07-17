package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMissingBearerToken(t *testing.T) {
	handler := Middleware(VerifierFunc(func(context.Context, string) (Claims, error) {
		t.Fatal("verifier must not run without a bearer token")
		return Claims{}, nil
	}), nil)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("protected handler must not run")
	}))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/me", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestAdminRoleRequired(t *testing.T) {
	handler := RequireRole("admin")(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodGet, "/admin", nil)
	request = request.WithContext(context.WithValue(request.Context(), claimsKey{}, Claims{Subject: "customer", Role: "customer"}))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
	}
}
