package nativeattestation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type Handler struct {
	service Operations
}

type Operations interface {
	IssueChallenge(context.Context, Binding) (Challenge, error)
	Verify(context.Context, uuid.UUID, Binding, string) (Token, error)
}

type ChallengeResponse struct {
	ID        uuid.UUID `json:"id"`
	Challenge string    `json:"challenge"`
	ExpiresAt string    `json:"expires_at"`
}

type TokenResponse struct {
	Attestation string    `json:"attestation"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func NewHandler(service Operations) *Handler {
	return &Handler{service: service}
}

func Routes(service Operations) httpx.RouterOption {
	handler := NewHandler(service)
	return func(router *chi.Mux) {
		router.Post("/native/attestations/challenge", handler.IssueChallenge)
		router.Post("/native/attestations/verify", handler.Verify)
	}
}

func (h *Handler) IssueChallenge(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if _, err := httpx.ReadIdempotencyKey(r); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	binding, err := bindingFromHeaders(r, user.ID)
	if err != nil {
		writeAttestationError(w, r, err)
		return
	}
	challenge, err := h.service.IssueChallenge(r.Context(), binding)
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		writeAttestationError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusCreated, ChallengeResponse{
		ID:        challenge.ID,
		Challenge: challenge.Secret,
		ExpiresAt: challenge.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if _, err := httpx.ReadIdempotencyKey(r); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	binding, err := bindingFromHeaders(r, user.ID)
	if err != nil {
		writeAttestationError(w, r, err)
		return
	}
	var input struct {
		ChallengeID uuid.UUID `json:"challenge_id"`
		Proof       string    `json:"proof"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid attestation request")
		return
	}
	token, err := h.service.Verify(r.Context(), input.ChallengeID, binding, input.Proof)
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		writeAttestationError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, TokenResponse{
		Attestation: token.Value,
		ExpiresAt:   token.ExpiresAt,
	})
}

func bindingFromHeaders(r *http.Request, userID int64) (Binding, error) {
	return Binding{
			UserID:       userID,
			BuildID:      r.Header.Get("X-Native-Build-Id"),
			Platform:     r.Header.Get("X-Native-Platform"),
			DeviceIDHash: r.Header.Get("X-Native-Device-Id-SHA256"),
			Physical:     r.Header.Get("X-Native-Is-Physical") == "true",
		}, validateBinding(Binding{
			UserID:       userID,
			BuildID:      r.Header.Get("X-Native-Build-Id"),
			Platform:     r.Header.Get("X-Native-Platform"),
			DeviceIDHash: r.Header.Get("X-Native-Device-Id-SHA256"),
			Physical:     r.Header.Get("X-Native-Is-Physical") == "true",
		})
}

func writeAttestationError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "native attestation rejected")
	case errors.Is(err, ErrExpired), errors.Is(err, ErrAlreadyConsumed), errors.Is(err, ErrInvalidState):
		httpx.WriteErrorCode(w, r, http.StatusConflict, "INVALID_STATE", "native attestation is not usable")
	default:
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid native attestation")
	}
}
