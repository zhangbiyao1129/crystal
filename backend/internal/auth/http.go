package auth

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type CurrentUserResponse struct {
	ID    uuid.UUID `json:"id"`
	Email *string   `json:"email"`
	Role  string    `json:"role"`
}

func CurrentUserRoute() httpx.RouterOption {
	return func(router *chi.Mux) {
		router.Get("/me", currentUser)
	}
}

func currentUser(w http.ResponseWriter, r *http.Request) {
	user, ok := UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	publicID, err := uuid.Parse(user.PublicID)
	if err != nil || publicID.Version() != 7 {
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "current user unavailable")
		return
	}
	var email *string
	if user.Email != "" {
		email = &user.Email
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, CurrentUserResponse{
		ID: publicID, Email: email, Role: user.Role,
	})
}
