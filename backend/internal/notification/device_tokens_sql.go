package notification

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type SQLDeviceTokenService struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

func NewSQLDeviceTokenService(pool *pgxpool.Pool, now func() time.Time) *SQLDeviceTokenService {
	if now == nil {
		now = time.Now
	}
	return &SQLDeviceTokenService{pool: pool, now: now}
}

func (s *SQLDeviceTokenService) Register(ctx context.Context, binding DeviceBinding, input PushTokenInput) (DeviceToken, error) {
	if !validDeviceBinding(binding) || input.Token == "" || len(input.Token) > 1024 || input.Platform != binding.Platform {
		return DeviceToken{}, ErrInvalidPushToken
	}
	if s == nil || s.pool == nil {
		return DeviceToken{}, fmt.Errorf("%w: database pool is required", ErrInvalidPushToken)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DeviceToken{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return DeviceToken{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return DeviceToken{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return DeviceToken{}, err
			}
			var token DeviceToken
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &token); err != nil {
				return DeviceToken{}, err
			}
			return token, nil
		}
	}

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, input.Token); err != nil {
		return DeviceToken{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, deviceKey(binding)); err != nil {
		return DeviceToken{}, err
	}

	existing, err := queryDeviceToken(ctx, tx, `WHERE token = $1 FOR UPDATE`, input.Token)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return DeviceToken{}, err
	}
	now := s.now()
	if err == nil {
		if !sameDevice(&existing, binding) {
			return DeviceToken{}, ErrPushTokenForbidden
		}
		record, err := updateDeviceToken(ctx, tx, existing.ID, input.Token, now, existing)
		if err != nil {
			return DeviceToken{}, err
		}
		return s.commitRegistration(ctx, tx, record, request, hasIdempotency)
	}

	existing, err = queryDeviceToken(ctx, tx, `
		WHERE user_id = $1
		  AND platform = $2
		  AND native_build_id = $3
		  AND rtrim(native_device_id_sha256) = $4
		FOR UPDATE
	`, binding.UserID, binding.Platform, binding.BuildID, binding.DeviceIDHash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return DeviceToken{}, err
	}
	if err == nil {
		record, err := updateDeviceToken(ctx, tx, existing.ID, input.Token, now, existing)
		if err != nil {
			return DeviceToken{}, err
		}
		return s.commitRegistration(ctx, tx, record, request, hasIdempotency)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return DeviceToken{}, err
	}
	var record DeviceToken
	if err := tx.QueryRow(ctx, `
		INSERT INTO device_push_tokens (
			public_id, user_id, token, platform, native_build_id,
			native_device_id_sha256, native_is_physical, enabled, last_seen_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, true, true, $7)
		RETURNING public_id, user_id, token, platform, native_build_id,
		          rtrim(native_device_id_sha256), enabled, last_seen_at
	`, id, binding.UserID, input.Token, binding.Platform, binding.BuildID, binding.DeviceIDHash, now).Scan(
		&record.ID, &record.UserID, &record.Token, &record.Platform,
		&record.BuildID, &record.DeviceIDHash, &record.Enabled, &record.LastSeenAt,
	); err != nil {
		return DeviceToken{}, err
	}
	return s.commitRegistration(ctx, tx, record, request, hasIdempotency)
}

func (s *SQLDeviceTokenService) Verify(ctx context.Context, binding DeviceBinding) (DeviceToken, error) {
	if !validDeviceBinding(binding) {
		return DeviceToken{}, ErrPushTokenForbidden
	}
	if s == nil || s.pool == nil {
		return DeviceToken{}, ErrPushTokenNotFound
	}
	var record DeviceToken
	err := s.pool.QueryRow(ctx, `
		SELECT public_id, user_id, token, platform, native_build_id,
		       rtrim(native_device_id_sha256), enabled, last_seen_at
		FROM device_push_tokens
		WHERE user_id = $1
		  AND platform = $2
		  AND native_build_id = $3
		  AND rtrim(native_device_id_sha256) = $4
		  AND native_is_physical
		  AND enabled
	`, binding.UserID, binding.Platform, binding.BuildID, binding.DeviceIDHash).Scan(
		&record.ID, &record.UserID, &record.Token, &record.Platform,
		&record.BuildID, &record.DeviceIDHash, &record.Enabled, &record.LastSeenAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return DeviceToken{}, ErrPushTokenNotFound
	}
	if err != nil {
		return DeviceToken{}, err
	}
	return record, nil
}

type deviceTokenQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func queryDeviceToken(ctx context.Context, querier deviceTokenQuerier, suffix string, args ...any) (DeviceToken, error) {
	var record DeviceToken
	err := querier.QueryRow(ctx, `
		SELECT public_id, user_id, token, platform, native_build_id,
		       rtrim(native_device_id_sha256), enabled, last_seen_at
		FROM device_push_tokens
		`+suffix, args...).Scan(
		&record.ID, &record.UserID, &record.Token, &record.Platform,
		&record.BuildID, &record.DeviceIDHash, &record.Enabled, &record.LastSeenAt,
	)
	return record, err
}

func updateDeviceToken(ctx context.Context, tx pgx.Tx, id uuid.UUID, token string, now time.Time, previous DeviceToken) (DeviceToken, error) {
	var record DeviceToken
	err := tx.QueryRow(ctx, `
		UPDATE device_push_tokens
		SET token = $2, enabled = true, last_seen_at = $3, updated_at = $3
		WHERE public_id = $1
		RETURNING public_id, user_id, token, platform, native_build_id,
		          rtrim(native_device_id_sha256), enabled, last_seen_at
	`, id, token, now).Scan(
		&record.ID, &record.UserID, &record.Token, &record.Platform,
		&record.BuildID, &record.DeviceIDHash, &record.Enabled, &record.LastSeenAt,
	)
	if err != nil {
		return DeviceToken{}, err
	}
	if record.UserID != previous.UserID || record.BuildID != previous.BuildID ||
		record.Platform != previous.Platform || record.DeviceIDHash != previous.DeviceIDHash {
		return DeviceToken{}, ErrPushTokenForbidden
	}
	return record, nil
}

func (s *SQLDeviceTokenService) commitRegistration(
	ctx context.Context,
	tx pgx.Tx,
	record DeviceToken,
	request httpx.IdempotencyRequest,
	hasIdempotency bool,
) (DeviceToken, error) {
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(record, httpx.RequestID(ctx))
		if err != nil {
			return DeviceToken{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusOK,
			ResponseBody: responseBody,
		}); err != nil {
			return DeviceToken{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return DeviceToken{}, err
	}
	return record, nil
}
