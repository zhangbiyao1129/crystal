package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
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
		{name: "preserves UUIDv7 middleware request ID", requestID: suppliedRequestID, wantRequestID: suppliedRequestID},
		{name: "generates UUIDv7 request ID", wantGeneratedUUID: true},
		{name: "replaces invalid text request ID", requestID: "not-a-uuid", wantGeneratedUUID: true},
		{name: "replaces UUIDv4 request ID", requestID: "550e8400-e29b-41d4-a716-446655440000", wantGeneratedUUID: true},
		{name: "replaces overlong request ID", requestID: "0198f2a0-3b2c-7d4e-8f90-123456789abc-extra", wantGeneratedUUID: true},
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
			if test.wantGeneratedUUID && test.requestID != "" && body.RequestID == test.requestID {
				t.Errorf("request_id = %q, want invalid supplied ID replaced", body.RequestID)
			}
		})
	}
}

func TestMethodNotAllowedErrorEnvelope(t *testing.T) {
	t.Parallel()

	request := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	response := httptest.NewRecorder()

	NewRouter().ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", contentType)
	}
	allowedMethods := strings.Fields(strings.ReplaceAll(response.Header().Get("Allow"), ",", " "))
	if !contains(allowedMethods, http.MethodGet) {
		t.Fatalf("Allow = %q, want it to contain GET", response.Header().Get("Allow"))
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
	if body.Error.Message != "method not allowed" {
		t.Errorf("error.message = %q, want method not allowed", body.Error.Message)
	}
	if !uuidV7Pattern.MatchString(body.RequestID) {
		t.Errorf("request_id = %q, want UUIDv7", body.RequestID)
	}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
