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
	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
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

type NativeAcceptanceOperations interface {
	IssueChallenge(context.Context, nativeattestation.Binding, AcceptancePurpose) (AcceptanceChallenge, error)
	Verify(context.Context, uuid.UUID, nativeattestation.Binding, AcceptancePurpose, string) (AcceptanceToken, error)
	RecordLoginProbe(context.Context, string, nativeattestation.Binding, LoginProvider) (LoginProbe, error)
	VerifyLoginProbe(context.Context, uuid.UUID, nativeattestation.Binding) (LoginProbe, error)
	RecordFlowStep(context.Context, string, nativeattestation.Binding, uuid.UUID, FlowStep) (FlowStepReceipt, error)
	VerifyFlowStep(context.Context, uuid.UUID, nativeattestation.Binding) (FlowStepReceipt, error)
}

type NativeAcceptanceHandler struct {
	service NativeAcceptanceOperations
}

type PushDeliveryOperations interface {
	ConfirmDevice(context.Context, uuid.UUID, uuid.UUID, nativeattestation.Binding, string) error
	VerifyDelivery(context.Context, uuid.UUID, nativeattestation.Binding) (PushDelivery, error)
}

type PushDeliveryHandler struct {
	service PushDeliveryOperations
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

type NativeAcceptanceChallengeResponse struct {
	ID        uuid.UUID `json:"id"`
	Challenge string    `json:"challenge"`
	ExpiresAt time.Time `json:"expires_at"`
}

type NativeAcceptanceTokenResponse struct {
	Attestation string    `json:"attestation"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type LoginProbeResponse struct {
	Provider       LoginProvider `json:"provider"`
	Result         string        `json:"result"`
	AppBuildID     string        `json:"app_build_id"`
	Platform       string        `json:"platform"`
	DeviceIDSHA256 string        `json:"device_id_sha256"`
	IsPhysical     bool          `json:"is_physical"`
}

type FlowStepResponse struct {
	OrderID        uuid.UUID `json:"order_id"`
	Step           FlowStep  `json:"step"`
	AppBuildID     string    `json:"app_build_id"`
	Platform       string    `json:"platform"`
	DeviceIDSHA256 string    `json:"device_id_sha256"`
	IsPhysical     bool      `json:"is_physical"`
}

type PushDeliveryVerificationResponse struct {
	OrderID         uuid.UUID  `json:"order_id"`
	TicketStatus    PushStatus `json:"ticket_status"`
	ReceiptStatus   PushStatus `json:"receipt_status"`
	DeviceConfirmed bool       `json:"device_confirmed"`
	Delivered       bool       `json:"delivered"`
	AppBuildID      string     `json:"app_build_id"`
	Platform        string     `json:"platform"`
	DeviceIDSHA256  string     `json:"device_id_sha256"`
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

func NativeAcceptanceRoutes(service NativeAcceptanceOperations) httpx.RouterOption {
	handler := &NativeAcceptanceHandler{service: service}
	return func(router *chi.Mux) {
		router.Post("/native/acceptance-attestations/challenge", handler.IssueChallenge)
		router.Post("/native/acceptance-attestations/verify", handler.Verify)
		router.Post("/native/login-probes", handler.RecordLoginProbe)
		router.Get("/native/login-probes/{id}/verification", handler.VerifyLoginProbe)
		router.Post("/native/flow-steps", handler.RecordFlowStep)
		router.Get("/native/flow-steps/{id}/verification", handler.VerifyFlowStep)
	}
}

func PushDeliveryRoutes(service PushDeliveryOperations) httpx.RouterOption {
	handler := &PushDeliveryHandler{service: service}
	return func(router *chi.Mux) {
		router.Post("/devices/push-deliveries/{id}/confirm", handler.ConfirmDevice)
		router.Get("/devices/push-deliveries/{id}/verification", handler.VerifyDelivery)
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

func (h *NativeAcceptanceHandler) IssueChallenge(w http.ResponseWriter, r *http.Request) {
	user, ok := authenticatedNativeUser(r)
	if !ok {
		writeNativeAuthError(w, r)
		return
	}
	if !requireIdempotency(w, r) {
		return
	}
	var input struct {
		Purpose AcceptancePurpose `json:"purpose"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid acceptance request")
		return
	}
	challenge, err := h.service.IssueChallenge(r.Context(), deviceBindingFromNativeHeaders(r, user.ID), input.Purpose)
	if err != nil {
		writeNativeAcceptanceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusCreated, NativeAcceptanceChallengeResponse{
		ID: challenge.ID, Challenge: challenge.Secret, ExpiresAt: challenge.ExpiresAt,
	})
}

func (h *NativeAcceptanceHandler) Verify(w http.ResponseWriter, r *http.Request) {
	user, ok := authenticatedNativeUser(r)
	if !ok {
		writeNativeAuthError(w, r)
		return
	}
	if !requireIdempotency(w, r) {
		return
	}
	var input struct {
		ChallengeID uuid.UUID         `json:"challenge_id"`
		Proof       string            `json:"proof"`
		Purpose     AcceptancePurpose `json:"purpose"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid acceptance request")
		return
	}
	if input.ChallengeID == uuid.Nil || input.ChallengeID.Version() != 7 {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid acceptance challenge id")
		return
	}
	token, err := h.service.Verify(r.Context(), input.ChallengeID, deviceBindingFromNativeHeaders(r, user.ID), input.Purpose, input.Proof)
	if err != nil {
		writeNativeAcceptanceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, NativeAcceptanceTokenResponse{
		Attestation: token.Value, ExpiresAt: token.ExpiresAt,
	})
}

func (h *NativeAcceptanceHandler) RecordLoginProbe(w http.ResponseWriter, r *http.Request) {
	user, ok := authenticatedNativeUser(r)
	if !ok {
		writeNativeAuthError(w, r)
		return
	}
	if !requireIdempotency(w, r) {
		return
	}
	acceptanceToken, ok := acceptanceTokenFromHeader(r)
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "acceptance attestation is required")
		return
	}
	var input struct {
		Provider LoginProvider `json:"provider"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid login probe")
		return
	}
	probe, err := h.service.RecordLoginProbe(r.Context(), acceptanceToken, deviceBindingFromNativeHeaders(r, user.ID), input.Provider)
	if err != nil {
		writeNativeAcceptanceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusCreated, loginProbeResponse(probe))
}

func (h *NativeAcceptanceHandler) VerifyLoginProbe(w http.ResponseWriter, r *http.Request) {
	user, ok := authenticatedNativeUser(r)
	if !ok {
		writeNativeAuthError(w, r)
		return
	}
	id, ok := nativePathID(r)
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid login probe id")
		return
	}
	probe, err := h.service.VerifyLoginProbe(r.Context(), id, deviceBindingFromNativeHeaders(r, user.ID))
	if err != nil {
		writeNativeAcceptanceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, loginProbeResponse(probe))
}

func (h *NativeAcceptanceHandler) RecordFlowStep(w http.ResponseWriter, r *http.Request) {
	user, ok := authenticatedNativeUser(r)
	if !ok {
		writeNativeAuthError(w, r)
		return
	}
	if !requireIdempotency(w, r) {
		return
	}
	acceptanceToken, ok := acceptanceTokenFromHeader(r)
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "acceptance attestation is required")
		return
	}
	var input struct {
		OrderID uuid.UUID `json:"order_id"`
		Step    FlowStep  `json:"step"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid flow step")
		return
	}
	receipt, err := h.service.RecordFlowStep(r.Context(), acceptanceToken, deviceBindingFromNativeHeaders(r, user.ID), input.OrderID, input.Step)
	if err != nil {
		writeNativeAcceptanceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusCreated, flowStepResponse(receipt))
}

func (h *NativeAcceptanceHandler) VerifyFlowStep(w http.ResponseWriter, r *http.Request) {
	user, ok := authenticatedNativeUser(r)
	if !ok {
		writeNativeAuthError(w, r)
		return
	}
	id, ok := nativePathID(r)
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid flow step id")
		return
	}
	receipt, err := h.service.VerifyFlowStep(r.Context(), id, deviceBindingFromNativeHeaders(r, user.ID))
	if err != nil {
		writeNativeAcceptanceError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, flowStepResponse(receipt))
}

func (h *PushDeliveryHandler) ConfirmDevice(w http.ResponseWriter, r *http.Request) {
	user, ok := authenticatedNativeUser(r)
	if !ok {
		writeNativeAuthError(w, r)
		return
	}
	if !requireIdempotency(w, r) {
		return
	}
	acceptanceToken, ok := acceptanceTokenFromHeader(r)
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "acceptance attestation is required")
		return
	}
	deliveryID, ok := nativePathID(r)
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid delivery id")
		return
	}
	var input struct {
		OrderID uuid.UUID `json:"order_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid delivery confirmation")
		return
	}
	binding := deviceBindingFromNativeHeaders(r, user.ID)
	if err := h.service.ConfirmDevice(r.Context(), deliveryID, input.OrderID, binding, acceptanceToken); err != nil {
		writePushDeliveryError(w, r, err)
		return
	}
	delivery, err := h.service.VerifyDelivery(r.Context(), deliveryID, binding)
	if err != nil {
		writePushDeliveryError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, pushDeliveryResponse(delivery))
}

func (h *PushDeliveryHandler) VerifyDelivery(w http.ResponseWriter, r *http.Request) {
	user, ok := authenticatedNativeUser(r)
	if !ok {
		writeNativeAuthError(w, r)
		return
	}
	deliveryID, ok := nativePathID(r)
	if !ok {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid delivery id")
		return
	}
	delivery, err := h.service.VerifyDelivery(r.Context(), deliveryID, deviceBindingFromNativeHeaders(r, user.ID))
	if err != nil {
		writePushDeliveryError(w, r, err)
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, pushDeliveryResponse(delivery))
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

func deviceBindingFromNativeHeaders(r *http.Request, userID int64) nativeattestation.Binding {
	return nativeattestation.Binding{
		UserID: userID, BuildID: r.Header.Get("X-Native-Build-Id"),
		Platform:     r.Header.Get("X-Native-Platform"),
		DeviceIDHash: r.Header.Get("X-Native-Device-Id-SHA256"),
		Physical:     r.Header.Get("X-Native-Is-Physical") == "true",
	}
}

func authenticatedNativeUser(r *http.Request) (*auth.LocalUser, bool) {
	user, ok := auth.UserFromContext(r.Context())
	return user, ok && user != nil
}

func writeNativeAuthError(w http.ResponseWriter, r *http.Request) {
	httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
}

func requireIdempotency(w http.ResponseWriter, r *http.Request) bool {
	if _, err := httpx.ReadIdempotencyKey(r); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key is required")
		return false
	}
	return true
}

func acceptanceTokenFromHeader(r *http.Request) (string, bool) {
	value := r.Header.Get("X-Native-Acceptance-Attestation")
	return value, len(value) >= 32 && len(value) <= 4096
}

func nativePathID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	return id, err == nil && id.Version() == 7
}

func loginProbeResponse(probe LoginProbe) LoginProbeResponse {
	return LoginProbeResponse{
		Provider: probe.Provider, Result: probe.Result, AppBuildID: probe.Binding.BuildID,
		Platform: probe.Binding.Platform, DeviceIDSHA256: probe.Binding.DeviceIDHash,
		IsPhysical: probe.Binding.Physical,
	}
}

func flowStepResponse(receipt FlowStepReceipt) FlowStepResponse {
	return FlowStepResponse{
		OrderID: receipt.OrderID, Step: receipt.Step, AppBuildID: receipt.Binding.BuildID,
		Platform: receipt.Binding.Platform, DeviceIDSHA256: receipt.Binding.DeviceIDHash,
		IsPhysical: receipt.Binding.Physical,
	}
}

func pushDeliveryResponse(delivery PushDelivery) PushDeliveryVerificationResponse {
	return PushDeliveryVerificationResponse{
		OrderID: delivery.OrderID, TicketStatus: delivery.ExpoTicketStatus,
		ReceiptStatus: delivery.ExpoReceiptStatus, DeviceConfirmed: delivery.DeviceConfirmed,
		Delivered: delivery.Delivered, AppBuildID: delivery.Binding.BuildID,
		Platform: delivery.Binding.Platform, DeviceIDSHA256: delivery.Binding.DeviceIDHash,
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

func writeNativeAcceptanceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidAcceptance), errors.Is(err, ErrInvalidLoginProbe), errors.Is(err, ErrInvalidFlowStep):
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid native acceptance request")
	case errors.Is(err, ErrAcceptanceForbidden):
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "native acceptance binding rejected")
	case errors.Is(err, ErrAcceptanceExpired), errors.Is(err, ErrAcceptanceConsumed), errors.Is(err, ErrAcceptanceInvalidState):
		httpx.WriteErrorCode(w, r, http.StatusConflict, "INVALID_STATE", "native acceptance is not usable")
	default:
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "native acceptance verification failed")
	}
}

func writePushDeliveryError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrPushDeliveryForbidden):
		httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "push delivery binding rejected")
	case errors.Is(err, ErrPushDeliveryInvalidState):
		httpx.WriteErrorCode(w, r, http.StatusConflict, "INVALID_STATE", "push delivery is not verified")
	case errors.Is(err, ErrAcceptanceExpired), errors.Is(err, ErrAcceptanceConsumed), errors.Is(err, ErrAcceptanceInvalidState):
		httpx.WriteErrorCode(w, r, http.StatusConflict, "INVALID_STATE", "acceptance attestation is not usable")
	default:
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid push delivery request")
	}
}
