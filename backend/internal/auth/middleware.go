package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

type UserStore interface {
	UpsertCustomer(context.Context, Claims) error
}

func Middleware(verifier Verifier, users UserStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			parts := strings.Fields(request.Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				writeUnauthorized(writer)
				return
			}
			claims, err := verifier.Verify(request.Context(), parts[1])
			if err != nil {
				writeUnauthorized(writer)
				return
			}
			if users != nil {
				if err := users.UpsertCustomer(request.Context(), claims); err != nil {
					writeUnauthorized(writer)
					return
				}
			}
			next.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), claimsKey{}, claims)))
		})
	}
}

func writeUnauthorized(writer http.ResponseWriter) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(writer).Encode(map[string]string{"code": "UNAUTHENTICATED"})
}

type claimsKey struct{}

func ClaimsFromContext(ctx context.Context) (Claims, bool) {
	claims, ok := ctx.Value(claimsKey{}).(Claims)
	return claims, ok
}

func RequireUser(ctx context.Context) (Claims, error) {
	claims, ok := ClaimsFromContext(ctx)
	if !ok {
		return Claims{}, ErrInvalidToken
	}
	return claims, nil
}
