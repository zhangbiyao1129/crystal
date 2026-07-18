package httpx

import (
	"net/http"
	"net/http/httptest"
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
