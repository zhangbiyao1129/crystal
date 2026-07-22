package observability

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegistryMiddlewareExportsHTTPMetrics(t *testing.T) {
	registry := NewRegistry()
	handler := registry.Middleware(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.WriteHeader(http.StatusCreated)
	}))

	request := httptest.NewRequest(http.MethodPost, "/designs", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	metrics := httptest.NewRecorder()
	registry.Handler().ServeHTTP(metrics, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := metrics.Body.String()
	if !strings.Contains(body, `aura_http_requests_total{method="POST",path="/designs",status="201"} 1`) {
		t.Fatalf("metrics = %q", body)
	}
}
