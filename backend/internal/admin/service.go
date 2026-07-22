package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/notification"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

var (
	ErrAdminRoleRequired = errors.New("admin role required")
	ErrInvalidRole       = errors.New("invalid role")
	ErrUserNotFound      = errors.New("user not found")
	ErrRoleReason        = errors.New("role change reason is required")
)

type Actor struct {
	UserID int64
	Role   string
}

type UserResponse struct {
	ID    uuid.UUID `json:"id"`
	Email *string   `json:"email"`
	Role  string    `json:"role"`
}

type AuditLog struct {
	ID             uuid.UUID  `json:"id"`
	Action         string     `json:"action"`
	TargetType     string     `json:"target_type"`
	TargetPublicID *uuid.UUID `json:"target_public_id"`
	CreatedAt      time.Time  `json:"created_at"`
}

type AuditLogListResponse struct {
	Items      []AuditLog `json:"items"`
	NextCursor *string    `json:"next_cursor"`
}

type UserListResponse struct {
	Items      []UserResponse `json:"items"`
	NextCursor *string        `json:"next_cursor"`
}

type SQLService struct {
	pool *pgxpool.Pool
}

func NewSQLService(pool *pgxpool.Pool) *SQLService {
	return &SQLService{pool: pool}
}

func (s *SQLService) ChangeRole(
	ctx context.Context,
	actor Actor,
	userID uuid.UUID,
	role string,
	reason string,
) (UserResponse, error) {
	if actor.Role != "admin" {
		return UserResponse{}, ErrAdminRoleRequired
	}
	role = strings.TrimSpace(role)
	if !validRole(role) {
		return UserResponse{}, ErrInvalidRole
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return UserResponse{}, ErrRoleReason
	}
	if s == nil || s.pool == nil {
		return UserResponse{}, ErrUserNotFound
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UserResponse{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return UserResponse{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return UserResponse{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return UserResponse{}, err
			}
			var result UserResponse
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &result); err != nil {
				return UserResponse{}, err
			}
			return result, nil
		}
	}

	var internalID int64
	var currentRole string
	var email *string
	if err := tx.QueryRow(ctx, `
		SELECT id, role::text, email
		FROM users
		WHERE public_id = $1
		FOR UPDATE
	`, userID).Scan(&internalID, &currentRole, &email); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserResponse{}, ErrUserNotFound
		}
		return UserResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE users
		SET role = $2, updated_at = now()
		WHERE id = $1
	`, internalID, role); err != nil {
		return UserResponse{}, err
	}

	before, err := json.Marshal(map[string]string{"role": currentRole})
	if err != nil {
		return UserResponse{}, err
	}
	after, err := json.Marshal(map[string]string{"role": role, "reason": reason})
	if err != nil {
		return UserResponse{}, err
	}
	auditID, err := uuid.NewV7()
	if err != nil {
		return UserResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (public_id, actor_user_id, action, target_type, target_public_id, before, after)
		VALUES ($1, $2, 'user.role_changed', 'user', $3, $4, $5)
	`, auditID, actor.UserID, userID, before, after); err != nil {
		return UserResponse{}, err
	}
	if err := notification.EnqueueTx(ctx, tx, "user.role_changed", map[string]string{
		"user_id": userID.String(),
		"role":    role,
	}); err != nil {
		return UserResponse{}, err
	}

	result := UserResponse{ID: userID, Email: email, Role: role}
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(result, httpx.RequestID(ctx))
		if err != nil {
			return UserResponse{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusOK,
			ResponseBody: responseBody,
		}); err != nil {
			return UserResponse{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return UserResponse{}, err
	}
	return result, nil
}

func (s *SQLService) ListAuditLogs(
	ctx context.Context,
	actor Actor,
	cursor *uuid.UUID,
	limit int,
) (AuditLogListResponse, error) {
	if actor.Role != "admin" {
		return AuditLogListResponse{}, ErrAdminRoleRequired
	}
	if s == nil || s.pool == nil {
		return AuditLogListResponse{}, errors.New("audit log unavailable")
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT public_id, action, target_type, target_public_id, created_at
		FROM audit_logs
		WHERE ($1::uuid IS NULL OR public_id > $1)
		ORDER BY public_id
		LIMIT $2
	`, cursor, limit+1)
	if err != nil {
		return AuditLogListResponse{}, err
	}
	defer rows.Close()

	items := make([]AuditLog, 0, limit)
	for rows.Next() {
		var item AuditLog
		if err := rows.Scan(&item.ID, &item.Action, &item.TargetType, &item.TargetPublicID, &item.CreatedAt); err != nil {
			return AuditLogListResponse{}, err
		}
		items = append(items, item)
		if len(items) == limit {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return AuditLogListResponse{}, err
	}
	response := AuditLogListResponse{Items: items}
	if len(items) == limit {
		next := items[len(items)-1].ID.String()
		response.NextCursor = &next
	}
	return response, nil
}

func (s *SQLService) ListUsers(
	ctx context.Context,
	actor Actor,
	cursor *uuid.UUID,
	limit int,
) (UserListResponse, error) {
	if actor.Role != "admin" {
		return UserListResponse{}, ErrAdminRoleRequired
	}
	if s == nil || s.pool == nil {
		return UserListResponse{}, errors.New("users unavailable")
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT public_id, email, role::text
		FROM users
		WHERE ($1::uuid IS NULL OR public_id > $1)
		ORDER BY public_id
		LIMIT $2
	`, cursor, limit+1)
	if err != nil {
		return UserListResponse{}, err
	}
	defer rows.Close()

	items := make([]UserResponse, 0, limit)
	for rows.Next() {
		var item UserResponse
		if err := rows.Scan(&item.ID, &item.Email, &item.Role); err != nil {
			return UserListResponse{}, err
		}
		items = append(items, item)
		if len(items) == limit {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return UserListResponse{}, err
	}
	response := UserListResponse{Items: items}
	if len(items) == limit {
		next := items[len(items)-1].ID.String()
		response.NextCursor = &next
	}
	return response, nil
}

func validRole(role string) bool {
	switch role {
	case "customer", "operator", "admin":
		return true
	default:
		return false
	}
}
