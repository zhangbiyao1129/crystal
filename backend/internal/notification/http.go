package notification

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

type UploadOperations interface {
	CreateSlot(context.Context, int64, UploadInput) (UploadSlot, error)
	Complete(context.Context, int64, uuid.UUID) (UploadFile, error)
}

type UploadHandler struct {
	service UploadOperations
}

type PushTokenOperations interface {
	Register(context.Context, DeviceBinding, PushTokenInput) (DeviceToken, error)
	Verify(context.Context, DeviceBinding) (DeviceToken, error)
}

type PushTokenHandler struct {
	service PushTokenOperations
}

type UploadSlotResponse struct {
	ID        uuid.UUID `json:"id"`
	ObjectKey string    `json:"object_key"`
	UploadURL string    `json:"upload_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

type UploadFileResponse struct {
	ID        uuid.UUID `json:"id"`
	ObjectKey string    `json:"object_key"`
	Status    string    `json:"status"`
}

type PushTokenResponse struct {
	ID       uuid.UUID `json:"id"`
	Platform string    `json:"platform"`
	Enabled  bool      `json:"enabled"`
}

type PushTokenVerificationResponse struct {
	Registered bool `json:"registered"`
	Enabled    bool `json:"enabled"`
}

func NewUploadHandler(service UploadOperations) *UploadHandler {
	return &UploadHandler{service: service}
}

func UploadRoutes(service UploadOperations) httpx.RouterOption {
	handler := NewUploadHandler(service)
	return func(router *chi.Mux) {
		router.Post("/uploads/presign", handler.CreateSlot)
		router.Post("/uploads/{id}/complete", handler.Complete)
	}
}

func PushTokenRoutes(service PushTokenOperations) httpx.RouterOption {
	handler := &PushTokenHandler{service: service}
	return func(router *chi.Mux) {
		router.Post("/devices/push-tokens", handler.Register)
		router.Get("/devices/push-tokens/verification", handler.Verify)
	}
}

func (h *UploadHandler) CreateSlot(w http.ResponseWriter, r *http.Request) {
	user, ok := uploadOperator(r)
	if !ok {
		writeUploadAuthorizationError(w, r, user)
		return
	}
	if _, err := httpx.ReadIdempotencyKey(r); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	var input UploadInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_UPLOAD", "invalid upload request")
		return
	}
	slot, err := h.service.CreateSlot(r.Context(), user.ID, input)
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		writeUploadError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusCreated, UploadSlotResponse{
		ID:        slot.ID,
		ObjectKey: slot.ObjectKey,
		UploadURL: slot.UploadURL,
		ExpiresAt: slot.ExpiresAt,
	})
}

func (h *UploadHandler) Complete(w http.ResponseWriter, r *http.Request) {
	user, ok := uploadOperator(r)
	if !ok {
		writeUploadAuthorizationError(w, r, user)
		return
	}
	if _, err := httpx.ReadIdempotencyKey(r); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	uploadID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || uploadID.Version() != 7 {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_UPLOAD", "invalid upload id")
		return
	}
	file, err := h.service.Complete(r.Context(), user.ID, uploadID)
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		writeUploadError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, UploadFileResponse{
		ID:        file.ID,
		ObjectKey: file.ObjectKey,
		Status:    "uploaded",
	})
}

func (h *PushTokenHandler) Register(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if _, err := httpx.ReadIdempotencyKey(r); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return
	}
	var input PushTokenInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid push token request")
		return
	}
	token, err := h.service.Register(r.Context(), deviceBindingFromHeaders(r, user.ID), input)
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		writePushTokenError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, PushTokenResponse{
		ID: token.ID, Platform: token.Platform, Enabled: token.Enabled,
	})
}

func (h *PushTokenHandler) Verify(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	token, err := h.service.Verify(r.Context(), deviceBindingFromHeaders(r, user.ID))
	if err != nil {
		writePushTokenError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, PushTokenVerificationResponse{
		Registered: true, Enabled: token.Enabled,
	})
}

func deviceBindingFromHeaders(r *http.Request, userID int64) DeviceBinding {
	return DeviceBinding{
		UserID:       userID,
		BuildID:      r.Header.Get("X-Native-Build-Id"),
		Platform:     r.Header.Get("X-Native-Platform"),
		DeviceIDHash: r.Header.Get("X-Native-Device-Id-SHA256"),
		Physical:     r.Header.Get("X-Native-Is-Physical") == "true",
	}
}

func uploadOperator(r *http.Request) (*auth.LocalUser, bool) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		return nil, false
	}
	return user, user.Role == "operator" || user.Role == "admin"
}

func writeUploadAuthorizationError(w http.ResponseWriter, r *http.Request, user *auth.LocalUser) {
	if user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "operator role required")
}

func writeUploadError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidUpload):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_UPLOAD", "invalid upload")
	case errors.Is(err, ErrUploadForbidden):
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "upload ownership rejected")
	case errors.Is(err, ErrUploadExpired):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "UPLOAD_EXPIRED", "upload slot expired")
	case errors.Is(err, ErrUploadMismatch):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "UPLOAD_MISMATCH", "uploaded object metadata mismatch")
	default:
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "upload service unavailable")
	}
}

func writePushTokenError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidPushToken):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid push token")
	case errors.Is(err, ErrPushTokenForbidden):
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "push token binding rejected")
	case errors.Is(err, ErrPushTokenNotFound):
		httpx.WriteErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "push token registration not found")
	default:
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "push token service unavailable")
	}
}
