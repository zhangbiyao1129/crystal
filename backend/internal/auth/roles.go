package auth

import (
	"encoding/json"
	"net/http"
)

func RequireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			claims, ok := ClaimsFromContext(request.Context())
			if !ok {
				writeUnauthorized(writer)
				return
			}
			if _, ok := allowed[claims.Role]; !ok {
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(writer).Encode(map[string]string{"code": "FORBIDDEN"})
				return
			}
			next.ServeHTTP(writer, request)
		})
	}
}
