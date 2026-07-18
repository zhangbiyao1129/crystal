package order

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/notification"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

var (
	ErrAdminRoleRequired = errors.New("admin role required")
	ErrTransitionReason  = errors.New("transition reason is required")
)

type AdminStatusActor struct {
	UserID int64
	Role   string
}

type AdminStatusTransitionResult struct {
	ID     uuid.UUID   `json:"id"`
	Status OrderStatus `json:"status"`
}

type SQLAdminStatusService struct {
	pool *pgxpool.Pool
}

func NewSQLAdminStatusService(pool *pgxpool.Pool) *SQLAdminStatusService {
	return &SQLAdminStatusService{pool: pool}
}

func (s *SQLAdminStatusService) Transition(
	ctx context.Context,
	actor AdminStatusActor,
	orderID uuid.UUID,
	to OrderStatus,
	reason string,
) (AdminStatusTransitionResult, error) {
	if actor.Role != "admin" {
		return AdminStatusTransitionResult{}, ErrAdminRoleRequired
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return AdminStatusTransitionResult{}, ErrTransitionReason
	}
	if s == nil || s.pool == nil {
		return AdminStatusTransitionResult{}, ErrOrderNotFound
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AdminStatusTransitionResult{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return AdminStatusTransitionResult{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return AdminStatusTransitionResult{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return AdminStatusTransitionResult{}, err
			}
			var result AdminStatusTransitionResult
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &result); err != nil {
				return AdminStatusTransitionResult{}, err
			}
			return result, nil
		}
	}

	var internalID int64
	var current string
	if err := tx.QueryRow(ctx, `
		SELECT id, status::text
		FROM orders
		WHERE public_id = $1
		FOR UPDATE
	`, orderID).Scan(&internalID, &current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AdminStatusTransitionResult{}, ErrOrderNotFound
		}
		return AdminStatusTransitionResult{}, err
	}
	if err := ValidateAdminTransition(OrderStatus(current), to); err != nil {
		return AdminStatusTransitionResult{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE orders
		SET status = $2, updated_at = now()
		WHERE id = $1
	`, internalID, to); err != nil {
		return AdminStatusTransitionResult{}, err
	}

	before, err := json.Marshal(map[string]string{"status": current})
	if err != nil {
		return AdminStatusTransitionResult{}, err
	}
	after, err := json.Marshal(map[string]string{"status": string(to), "reason": reason})
	if err != nil {
		return AdminStatusTransitionResult{}, err
	}
	auditID, err := uuid.NewV7()
	if err != nil {
		return AdminStatusTransitionResult{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (public_id, actor_user_id, action, target_type, target_public_id, before, after)
		VALUES ($1, $2, 'order.status_changed', 'order', $3, $4, $5)
	`, auditID, actor.UserID, orderID, before, after); err != nil {
		return AdminStatusTransitionResult{}, err
	}

	payload := map[string]string{
		"order_id": orderID.String(),
		"status":   string(to),
	}
	if err := notification.EnqueueTx(ctx, tx, "order.status_changed", payload); err != nil {
		return AdminStatusTransitionResult{}, err
	}
	result := AdminStatusTransitionResult{ID: orderID, Status: to}
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(result, httpx.RequestID(ctx))
		if err != nil {
			return AdminStatusTransitionResult{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusOK,
			ResponseBody: responseBody,
		}); err != nil {
			return AdminStatusTransitionResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminStatusTransitionResult{}, err
	}
	return result, nil
}
