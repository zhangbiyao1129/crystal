package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
)

// stubUpserter 记录是否被调用，用于确认缺失 token 时不落库。
type stubUpserter struct{ called bool }

func (s *stubUpserter) UpsertLocalUser(context.Context, *Claims) (*LocalUser, error) {
	s.called = true
	return &LocalUser{ID: 1, ClerkUserID: "stub", Role: "customer"}, nil
}

func TestMissingBearerToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa key: %v", err)
	}
	stub := &stubUpserter{}
	mw := middlewareWith(NewVerifier(&key.PublicKey), stub)
	nextCalled := false
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { nextCalled = true }))

	// 无 Authorization 头
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/me", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no header: status=%d, want 401", rec.Code)
	}

	// 非 Bearer 前缀
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Basic abc")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("basic auth: status=%d, want 401", rec.Code)
	}

	// 无效 Bearer token
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer not-a-jwt")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad token: status=%d, want 401", rec.Code)
	}

	if nextCalled {
		t.Fatal("next handler must not run for unauthenticated requests")
	}
	if stub.called {
		t.Fatal("upsert must not run when bearer token missing/invalid")
	}
}

func TestAdminRoleRequired(t *testing.T) {
	guarded := RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// customer 触达 admin 路由 → 403
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/orders", nil)
	req = req.WithContext(context.WithValue(req.Context(), userContextKey, &LocalUser{Role: "customer"}))
	guarded.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("customer -> admin: status=%d, want 403", rec.Code)
	}

	// operator 也不足以触达 admin → 403
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/admin/orders", nil)
	req = req.WithContext(context.WithValue(req.Context(), userContextKey, &LocalUser{Role: "operator"}))
	guarded.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("operator -> admin: status=%d, want 403", rec.Code)
	}

	// admin 通过 → 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/admin/orders", nil)
	req = req.WithContext(context.WithValue(req.Context(), userContextKey, &LocalUser{Role: "admin"}))
	guarded.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin -> admin: status=%d, want 200", rec.Code)
	}

	// 无用户上下文（未认证）→ 401
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/admin/orders", nil)
	guarded.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no user -> admin: status=%d, want 401", rec.Code)
	}
}
