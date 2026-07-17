package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

var uuidV7Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNotFoundErrorEnvelope(t *testing.T) {
	t.Parallel()

	const suppliedRequestID = "0198f2a0-3b2c-7d4e-8f90-123456789abc"
	tests := []struct {
		name              string
		requestID         string
		wantRequestID     string
		wantGeneratedUUID bool
	}{
		{name: "preserves middleware request ID", requestID: suppliedRequestID, wantRequestID: suppliedRequestID},
		{name: "generates UUIDv7 request ID", wantGeneratedUUID: true},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/unknown", nil)
			if test.requestID != "" {
				request.Header.Set("X-Request-Id", test.requestID)
			}
			response := httptest.NewRecorder()

			NewRouter().ServeHTTP(response, request)

			if response.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
			}
			if contentType := response.Header().Get("Content-Type"); contentType != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", contentType)
			}

			var body struct {
				Error struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
				RequestID string `json:"request_id"`
			}
			if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Error.Code != "NOT_FOUND" {
				t.Errorf("error.code = %q, want NOT_FOUND", body.Error.Code)
			}
			if body.Error.Message == "" {
				t.Error("error.message is empty")
			}
			if test.wantRequestID != "" && body.RequestID != test.wantRequestID {
				t.Errorf("request_id = %q, want middleware request ID %q", body.RequestID, test.wantRequestID)
			}
			if test.wantGeneratedUUID && !uuidV7Pattern.MatchString(body.RequestID) {
				t.Errorf("request_id = %q, want generated UUIDv7", body.RequestID)
			}
		})
	}
}
