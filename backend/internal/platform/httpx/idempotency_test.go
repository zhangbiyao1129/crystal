package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadIdempotencyKeyValidatesContractLength(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
		ok    bool
	}{
		{name: "valid", value: "idempotency-key-0001", want: "idempotency-key-0001", ok: true},
		{name: "missing", value: "", ok: false},
		{name: "too short", value: "short", ok: false},
		{name: "too long", value: "123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890", ok: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/write", nil)
			request.Header.Set("Idempotency-Key", test.value)
			got, err := ReadIdempotencyKey(request)
			if (err == nil) != test.ok || got != test.want {
				t.Fatalf("key=%q err=%v, want key=%q ok=%v", got, err, test.want, test.ok)
			}
		})
	}
}

type memoryIdempotencyStore struct {
	record *IdempotencyRecord
}

func (s *memoryIdempotencyStore) Lookup(_ int64, _ string, _ string) (IdempotencyRecord, bool, error) {
	if s.record == nil {
		return IdempotencyRecord{}, false, nil
	}
	return *s.record, true, nil
}

func (s *memoryIdempotencyStore) Save(_ int64, _ string, _ string, record IdempotencyRecord) error {
	s.record = &record
	return nil
}

func TestIdempotencyMiddlewareReplaysAndRejectsConflicts(t *testing.T) {
	store := &memoryIdempotencyStore{}
	calls := 0
	handler := IdempotencyMiddleware(store, func(ctx context.Context) (int64, bool) {
		return 7, ctx != nil
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":"one"}}`))
	}))

	first := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/designs", strings.NewReader(`{"name":"one"}`))
	request.Header.Set("Idempotency-Key", "middleware-key-0001")
	handler.ServeHTTP(first, request)
	if first.Code != http.StatusCreated || calls != 1 {
		t.Fatalf("first response status=%d calls=%d, want 201/1", first.Code, calls)
	}

	second := httptest.NewRecorder()
	replay := httptest.NewRequest(http.MethodPost, "/designs", strings.NewReader(`{"name":"one"}`))
	replay.Header.Set("Idempotency-Key", "middleware-key-0001")
	handler.ServeHTTP(second, replay)
	if second.Code != http.StatusCreated || second.Body.String() != first.Body.String() || calls != 1 {
		t.Fatalf("replay status=%d body=%q calls=%d, want exact response and no second call", second.Code, second.Body.String(), calls)
	}

	conflict := httptest.NewRecorder()
	different := httptest.NewRequest(http.MethodPost, "/designs", strings.NewReader(`{"name":"two"}`))
	different.Header.Set("Idempotency-Key", "middleware-key-0001")
	handler.ServeHTTP(conflict, different)
	if conflict.Code != http.StatusConflict || !strings.Contains(conflict.Body.String(), "IDEMPOTENCY_CONFLICT") || calls != 1 {
		t.Fatalf("conflict status=%d body=%q calls=%d, want 409/conflict/no second call", conflict.Code, conflict.Body.String(), calls)
	}
}

func TestSQLIdempotencyStoreNilPoolDoesNotPanic(t *testing.T) {
	store := NewSQLIdempotencyStore(nil)
	if store == nil {
		t.Fatal("store is nil")
	}
	_, _, err := store.Lookup(7, "POST /designs", "middleware-key-0001")
	if !errors.Is(err, ErrIdempotencyUnavailable) {
		t.Fatalf("nil pool lookup error = %v, want ErrIdempotencyUnavailable", err)
	}
}
