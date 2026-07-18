package admin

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
	ErrInvalidShippingRate = errors.New("invalid shipping rate")
	ErrShippingRateReason  = errors.New("shipping rate reason is required")
)

type ShippingRateInput struct {
	Name        string `json:"name"`
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

type ShippingRate struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	AmountCents int64     `json:"amount_cents"`
	Country     string    `json:"country"`
	Active      bool      `json:"active"`
}

type SQLShippingService struct {
	pool *pgxpool.Pool
}

func NewSQLShippingService(pool *pgxpool.Pool) *SQLShippingService {
	return &SQLShippingService{pool: pool}
}

func (s *SQLShippingService) ReplaceUSRate(
	ctx context.Context,
	actor Actor,
	input ShippingRateInput,
) (ShippingRate, error) {
	if actor.Role != "admin" {
		return ShippingRate{}, ErrAdminRoleRequired
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Name == "" || input.AmountCents < 0 {
		return ShippingRate{}, ErrInvalidShippingRate
	}
	if input.Reason == "" {
		return ShippingRate{}, ErrShippingRateReason
	}
	if s == nil || s.pool == nil {
		return ShippingRate{}, errors.New("shipping rate unavailable")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ShippingRate{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return ShippingRate{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return ShippingRate{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return ShippingRate{}, err
			}
			var result ShippingRate
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &result); err != nil {
				return ShippingRate{}, err
			}
			return result, nil
		}
	}

	var old ShippingRate
	err = tx.QueryRow(ctx, `
		SELECT public_id, name, amount_cents
		FROM shipping_rates
		WHERE country = 'US' AND active
		FOR UPDATE
	`).Scan(&old.ID, &old.Name, &old.AmountCents)
	if errors.Is(err, pgx.ErrNoRows) {
		old = ShippingRate{Country: "US"}
	} else if err != nil {
		return ShippingRate{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE shipping_rates
		SET active = false
		WHERE country = 'US' AND active
	`); err != nil {
		return ShippingRate{}, err
	}
	newID, err := uuid.NewV7()
	if err != nil {
		return ShippingRate{}, err
	}
	result := ShippingRate{
		ID: newID, Name: input.Name, AmountCents: input.AmountCents, Country: "US", Active: true,
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO shipping_rates (public_id, name, amount_cents, country, active)
		VALUES ($1, $2, $3, 'US', true)
	`, result.ID, result.Name, result.AmountCents); err != nil {
		return ShippingRate{}, err
	}
	before, err := json.Marshal(map[string]any{
		"active": old.Active, "amount_cents": old.AmountCents, "name": old.Name,
		"shipping_rate_public_id": old.ID.String(),
	})
	if err != nil {
		return ShippingRate{}, err
	}
	after, err := json.Marshal(map[string]any{
		"active": true, "amount_cents": result.AmountCents, "name": result.Name,
		"reason": input.Reason, "shipping_rate_public_id": result.ID.String(),
	})
	if err != nil {
		return ShippingRate{}, err
	}
	auditID, err := uuid.NewV7()
	if err != nil {
		return ShippingRate{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (public_id, actor_user_id, action, target_type, target_public_id, before, after)
		VALUES ($1, $2, 'shipping_rate.replaced', 'shipping_rate', $3, $4, $5)
	`, auditID, actor.UserID, result.ID, before, after); err != nil {
		return ShippingRate{}, err
	}
	if err := notification.EnqueueTx(ctx, tx, "shipping_rate.replaced", map[string]string{
		"shipping_rate_id": result.ID.String(),
	}); err != nil {
		return ShippingRate{}, err
	}
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(result, httpx.RequestID(ctx))
		if err != nil {
			return ShippingRate{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash: request.RequestHash, ResponseCode: http.StatusOK, ResponseBody: responseBody,
		}); err != nil {
			return ShippingRate{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ShippingRate{}, err
	}
	return result, nil
}
