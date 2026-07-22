package httpx

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

type RouterOption func(*chi.Mux)
type ReadinessCheck func(context.Context) error

func Mount(method string, path string, handler http.Handler) RouterOption {
	return func(router *chi.Mux) {
		router.Method(method, path, handler)
	}
}

func NewRouter(options ...RouterOption) http.Handler {
	router := chi.NewRouter()
	router.Use(requestID)
	router.Get("/healthz", healthz)
	for _, option := range options {
		option(router)
	}
	router.NotFound(notFound)
	router.MethodNotAllowed(func(response http.ResponseWriter, request *http.Request) {
		methodNotAllowed(response, request, router)
	})
	return router
}

func WithOperationalEndpoints(next http.Handler, readiness ReadinessCheck, metrics http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/readyz", func(response http.ResponseWriter, request *http.Request) {
		if readiness != nil {
			if err := readiness(request.Context()); err != nil {
				WriteErrorCode(response, request, http.StatusServiceUnavailable, "NOT_READY", "service is not ready")
				return
			}
		}
		response.Header().Set("Content-Type", "application/json")
		response.WriteHeader(http.StatusOK)
		_, _ = response.Write([]byte(`{"status":"ready"}`))
	})
	if metrics != nil {
		mux.Handle("/metrics", metrics)
	}
	mux.Handle("/", next)
	return mux
}

func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requestID := request.Header.Get("X-Request-Id")
		parsedRequestID, err := uuid.Parse(requestID)
		if err != nil || parsedRequestID.Version() != 7 || parsedRequestID.String() != requestID {
			requestID = uuid.Must(uuid.NewV7()).String()
		}

		request = request.WithContext(context.WithValue(request.Context(), middleware.RequestIDKey, requestID))
		next.ServeHTTP(response, request)
	})
}

func notFound(response http.ResponseWriter, request *http.Request) {
	writeError(response, request, http.StatusNotFound, "route not found")
}

func methodNotAllowed(response http.ResponseWriter, request *http.Request, routes chi.Routes) {
	response.Header().Set("Allow", strings.Join(allowedMethods(routes, request.URL.Path), ", "))
	writeError(response, request, http.StatusMethodNotAllowed, "method not allowed")
}

func allowedMethods(routes chi.Routes, path string) []string {
	methods := []string{
		http.MethodGet,
		http.MethodHead,
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
		http.MethodConnect,
		http.MethodOptions,
		http.MethodTrace,
	}
	allowed := make([]string, 0, len(methods))
	for _, method := range methods {
		if routes.Match(chi.NewRouteContext(), method, path) {
			allowed = append(allowed, method)
		}
	}
	return allowed
}

func writeError(response http.ResponseWriter, request *http.Request, status int, message string) {
	WriteErrorCode(response, request, status, "NOT_FOUND", message)
}

func WriteErrorCode(response http.ResponseWriter, request *http.Request, status int, code string, message string) {
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		RequestID string `json:"request_id"`
	}{
		Error: struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}{
			Code:    code,
			Message: message,
		},
		RequestID: middleware.GetReqID(request.Context()),
	})
}

func WriteEnvelope(response http.ResponseWriter, request *http.Request, status int, data any) {
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(struct {
		Data      any    `json:"data"`
		RequestID string `json:"request_id"`
	}{
		Data:      data,
		RequestID: middleware.GetReqID(request.Context()),
	})
}

func healthz(response http.ResponseWriter, _ *http.Request) {
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(response).Encode(struct {
		Status string `json:"status"`
	}{Status: "ok"})
}
