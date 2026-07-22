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
	record    *IdempotencyRecord
	saveCalls int
}

func (s *memoryIdempotencyStore) Lookup(_ context.Context, _ int64, _ string, _ string) (IdempotencyRecord, bool, error) {
	if s.record == nil {
		return IdempotencyRecord{}, false, nil
	}
	return *s.record, true, nil
}

func (s *memoryIdempotencyStore) Save(_ context.Context, _ int64, _ string, _ string, record IdempotencyRecord) error {
	s.saveCalls++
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
	store.record = &IdempotencyRecord{
		RequestHash:  HashIdempotencyRequest(request, []byte(`{"name":"one"}`)),
		ResponseCode: first.Code,
		ResponseBody: first.Body.Bytes(),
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

func TestIdempotencyMiddlewarePassesMetadataWithoutSavingAfterHandler(t *testing.T) {
	store := &memoryIdempotencyStore{}
	handler := IdempotencyMiddleware(store, func(context.Context) (int64, bool) {
		return 7, true
	})(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		metadata, ok := IdempotencyRequestFromContext(request.Context())
		if !ok {
			t.Fatal("idempotency metadata missing from request context")
		}
		if metadata.UserID != 7 || metadata.Route != "POST /designs" ||
			metadata.Key != "middleware-key-0002" ||
			metadata.RequestHash != HashIdempotencyRequest(request, []byte(`{"name":"one"}`)) {
			t.Fatalf("idempotency metadata = %+v, want user, route, key and request hash", metadata)
		}
		w.WriteHeader(http.StatusCreated)
	}))

	request := httptest.NewRequest(http.MethodPost, "/designs", strings.NewReader(`{"name":"one"}`))
	request.Header.Set("Idempotency-Key", "middleware-key-0002")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status=%d, want 201", response.Code)
	}
	if store.saveCalls != 0 {
		t.Fatalf("save calls=%d, want 0 because business transaction owns persistence", store.saveCalls)
	}
}

func TestIdempotencyMiddlewareIncludesNativeBindingHeadersInRequestHash(t *testing.T) {
	store := &memoryIdempotencyStore{}
	hashes := make([]string, 0, 2)
	handler := IdempotencyMiddleware(store, func(context.Context) (int64, bool) {
		return 7, true
	})(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		metadata, ok := IdempotencyRequestFromContext(request.Context())
		if !ok {
			t.Fatal("idempotency metadata missing from request context")
		}
		hashes = append(hashes, metadata.RequestHash)
		w.WriteHeader(http.StatusCreated)
	}))

	for _, deviceHash := range []string{
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	} {
		request := httptest.NewRequest(http.MethodPost, "/native/attestations/challenge", strings.NewReader(`{}`))
		request.Header.Set("Idempotency-Key", "middleware-key-native-0001")
		request.Header.Set("X-Native-Build-Id", "ios-build-1")
		request.Header.Set("X-Native-Platform", "ios")
		request.Header.Set("X-Native-Device-Id-SHA256", deviceHash)
		request.Header.Set("X-Native-Is-Physical", "true")
		handler.ServeHTTP(httptest.NewRecorder(), request)
	}

	if len(hashes) != 2 {
		t.Fatalf("hash count=%d, want 2", len(hashes))
	}
	if hashes[0] == hashes[1] {
		t.Fatalf("native request hashes are equal, want device binding to affect idempotency")
	}
}

func TestWriteIdempotencyConflict(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/designs", nil)
	response := httptest.NewRecorder()

	if !WriteIdempotencyConflict(response, request, ErrIdempotencyConflict) {
		t.Fatal("idempotency conflict was not handled")
	}
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"IDEMPOTENCY_CONFLICT"`) {
		t.Fatalf("response status=%d body=%s, want idempotency conflict", response.Code, response.Body.String())
	}
	if WriteIdempotencyConflict(httptest.NewRecorder(), request, errors.New("other")) {
		t.Fatal("unrelated error should not be handled")
	}
}

func TestSQLIdempotencyStoreNilPoolDoesNotPanic(t *testing.T) {
	store := NewSQLIdempotencyStore(nil)
	if store == nil {
		t.Fatal("store is nil")
	}
	_, _, err := store.Lookup(context.Background(), 7, "POST /designs", "middleware-key-0001")
	if !errors.Is(err, ErrIdempotencyUnavailable) {
		t.Fatalf("nil pool lookup error = %v, want ErrIdempotencyUnavailable", err)
	}
}
