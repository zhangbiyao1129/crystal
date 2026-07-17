package integration

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/zhangxiuzi/crystal/backend/internal/auth"
)

func TestValidJWTCreatesLocalUser(t *testing.T) {
	store := newAuthStore()
	middleware := auth.Middleware(auth.StaticVerifier{Tokens: map[string]auth.Claims{"jwt-user": {Subject: "clerk-user", Email: "user@example.com"}}}, store)
	if err := store.request(context.Background(), middleware); err != nil {
		t.Fatal(err)
	}
	if store.count() != 1 {
		t.Fatalf("local user count = %d, want 1", store.count())
	}
}

func TestRepeatedJWTDoesNotDuplicateUser(t *testing.T) {
	store := newAuthStore()
	for range 2 {
		if err := store.request(context.Background(), auth.Middleware(auth.StaticVerifier{Tokens: map[string]auth.Claims{"jwt-user": {Subject: "clerk-user"}}}, store)); err != nil {
			t.Fatal(err)
		}
	}
	if store.count() != 1 {
		t.Fatalf("local user count = %d, want 1", store.count())
	}
}

func TestConcurrentFirstLogin(t *testing.T) {
	store := newAuthStore()
	middleware := auth.Middleware(auth.StaticVerifier{Tokens: map[string]auth.Claims{"jwt-user": {Subject: "clerk-user"}}}, store)
	var wait sync.WaitGroup
	for range 8 {
		wait.Add(1)
		go func() { defer wait.Done(); _ = store.request(context.Background(), middleware) }()
	}
	wait.Wait()
	if store.count() != 1 {
		t.Fatalf("local user count = %d, want 1", store.count())
	}
}

type authStore struct {
	mu    sync.Mutex
	users map[string]auth.Claims
}

func newAuthStore() *authStore { return &authStore{users: make(map[string]auth.Claims)} }
func (store *authStore) UpsertCustomer(_ context.Context, claims auth.Claims) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.users[claims.Subject] = claims
	return nil
}
func (store *authStore) count() int {
	store.mu.Lock()
	defer store.mu.Unlock()
	return len(store.users)
}
func (store *authStore) request(ctx context.Context, middleware func(http.Handler) http.Handler) error {
	request := httptest.NewRequest(http.MethodGet, "/me", nil)
	request.Header.Set("Authorization", "Bearer jwt-user")
	response := httptest.NewRecorder()
	middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(response, request.WithContext(ctx))
	if response.Code != http.StatusOK {
		return fmt.Errorf("status = %d", response.Code)
	}
	return nil
}
