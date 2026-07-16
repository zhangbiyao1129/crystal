package httpx

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

func NewRouter() http.Handler {
	router := chi.NewRouter()
	router.Use(requestID)
	router.Get("/healthz", healthz)
	router.NotFound(notFound)
	router.MethodNotAllowed(methodNotAllowed)
	return router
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

func methodNotAllowed(response http.ResponseWriter, request *http.Request) {
	writeError(response, request, http.StatusMethodNotAllowed, "method not allowed")
}

func writeError(response http.ResponseWriter, request *http.Request, status int, message string) {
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
			Code:    "NOT_FOUND",
			Message: message,
		},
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
