package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type RoleOperations interface {
	ChangeRole(context.Context, Actor, uuid.UUID, string, string) (UserResponse, error)
}

type AuditOperations interface {
	ListAuditLogs(context.Context, Actor, *uuid.UUID, int) (AuditLogListResponse, error)
}

type UserOperations interface {
	ListUsers(context.Context, Actor, *uuid.UUID, int) (UserListResponse, error)
}

type Handler struct {
	role  RoleOperations
	audit AuditOperations
	users UserOperations
}

func Routes(role RoleOperations, audit AuditOperations, users ...UserOperations) httpx.RouterOption {
	var userOperations UserOperations
	if len(users) > 0 {
		userOperations = users[0]
	}
	handler := &Handler{role: role, audit: audit, users: userOperations}
	return func(router *chi.Mux) {
		router.Patch("/admin/users/{id}/role", handler.ChangeRole)
		router.Get("/admin/audit-logs", handler.ListAuditLogs)
		if len(users) > 0 {
			router.Get("/admin/users", handler.ListUsers)
		}
	}
}

func (h *Handler) ChangeRole(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	targetID, err := parseUUIDv7(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid user id")
		return
	}
	var input struct {
		Role   string `json:"role"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid role change")
		return
	}
	result, err := h.role.ChangeRole(r.Context(), Actor{
		UserID: user.ID,
		Role:   user.Role,
	}, targetID, strings.TrimSpace(input.Role), strings.TrimSpace(input.Reason))
	if err != nil {
		if httpx.WriteIdempotencyConflict(w, r, err) {
			return
		}
		switch {
		case errors.Is(err, ErrAdminRoleRequired):
			httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "admin role required")
		case errors.Is(err, ErrInvalidRole), errors.Is(err, ErrRoleReason):
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_INPUT", "invalid role change")
		case errors.Is(err, ErrUserNotFound):
			httpx.WriteErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "user not found")
		default:
			httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "role change unavailable")
		}
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}

func (h *Handler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	var cursor *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("cursor")); raw != "" {
		parsed, err := parseUUIDv7(raw)
		if err != nil {
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_CURSOR", "invalid audit cursor")
			return
		}
		cursor = &parsed
	}
	result, err := h.audit.ListAuditLogs(r.Context(), Actor{
		UserID: user.ID,
		Role:   user.Role,
	}, cursor, 50)
	if err != nil {
		if errors.Is(err, ErrAdminRoleRequired) {
			httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "admin role required")
			return
		}
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "audit logs unavailable")
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		httpx.WriteErrorCode(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if h.users == nil {
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "users unavailable")
		return
	}
	var cursor *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("cursor")); raw != "" {
		parsed, err := parseUUIDv7(raw)
		if err != nil {
			httpx.WriteErrorCode(w, r, http.StatusBadRequest, "INVALID_CURSOR", "invalid user cursor")
			return
		}
		cursor = &parsed
	}
	result, err := h.users.ListUsers(r.Context(), Actor{
		UserID: user.ID,
		Role:   user.Role,
	}, cursor, 50)
	if err != nil {
		if errors.Is(err, ErrAdminRoleRequired) {
			httpx.WriteErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "admin role required")
			return
		}
		httpx.WriteErrorCode(w, r, http.StatusInternalServerError, "INTERNAL", "users unavailable")
		return
	}
	httpx.WriteEnvelope(w, r, http.StatusOK, result)
}

func parseUUIDv7(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil || id.Version() != 7 {
		return uuid.Nil, errors.New("invalid uuid v7")
	}
	return id, nil
}
