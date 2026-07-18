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
	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type SQLNativeAcceptanceService struct {
	pool     *pgxpool.Pool
	verifier nativeattestation.Verifier
	now      func() time.Time
}

func NewSQLNativeAcceptanceService(pool *pgxpool.Pool, verifier nativeattestation.Verifier, now func() time.Time) *SQLNativeAcceptanceService {
	if now == nil {
		now = time.Now
	}
	return &SQLNativeAcceptanceService{pool: pool, verifier: verifier, now: now}
}

func (s *SQLNativeAcceptanceService) IssueChallenge(ctx context.Context, binding nativeattestation.Binding, purpose AcceptancePurpose) (AcceptanceChallenge, error) {
	if !validAcceptanceBinding(binding) || !validAcceptancePurpose(purpose) {
		return AcceptanceChallenge{}, ErrInvalidAcceptance
	}
	if s == nil || s.pool == nil {
		return AcceptanceChallenge{}, ErrInvalidAcceptance
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AcceptanceChallenge{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return AcceptanceChallenge{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return AcceptanceChallenge{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return AcceptanceChallenge{}, err
			}
			var challenge AcceptanceChallenge
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &challenge); err != nil {
				return AcceptanceChallenge{}, err
			}
			return challenge, nil
		}
	}

	lockKey := fmt.Sprintf("%d:%s:%s:%s:%s", binding.UserID, purpose, binding.BuildID, binding.Platform, binding.DeviceIDHash)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lockKey); err != nil {
		return AcceptanceChallenge{}, err
	}
	now := s.now()
	if _, err := tx.Exec(ctx, `
		UPDATE native_acceptance_attestations
		SET closed_at = $6
		WHERE user_id = $1
		  AND purpose = $2
		  AND native_build_id = $3
		  AND native_platform = $4
		  AND rtrim(native_device_id_sha256) = $5
		  AND closed_at IS NULL
	`, binding.UserID, string(purpose), binding.BuildID, binding.Platform, binding.DeviceIDHash, now); err != nil {
		return AcceptanceChallenge{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return AcceptanceChallenge{}, err
	}
	challenge := AcceptanceChallenge{
		ID:        id,
		Secret:    id.String(),
		Binding:   binding,
		Purpose:   purpose,
		ExpiresAt: now.Add(5 * time.Minute),
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO native_acceptance_attestations (
			public_id, user_id, purpose, native_build_id, native_platform,
			native_device_id_sha256, challenge_hash, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, challenge.ID, binding.UserID, string(purpose), binding.BuildID, binding.Platform,
		binding.DeviceIDHash, nativeattestation.HashToken(challenge.Secret), challenge.ExpiresAt); err != nil {
		return AcceptanceChallenge{}, err
	}
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(challenge, httpx.RequestID(ctx))
		if err != nil {
			return AcceptanceChallenge{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusCreated,
			ResponseBody: responseBody,
		}); err != nil {
			return AcceptanceChallenge{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return AcceptanceChallenge{}, err
	}
	return challenge, nil
}

func (s *SQLNativeAcceptanceService) Verify(ctx context.Context, challengeID uuid.UUID, binding nativeattestation.Binding, purpose AcceptancePurpose, proof string) (AcceptanceToken, error) {
	if !validAcceptanceBinding(binding) || !validAcceptancePurpose(purpose) {
		return AcceptanceToken{}, ErrInvalidAcceptance
	}
	if s == nil || s.pool == nil || s.verifier == nil {
		return AcceptanceToken{}, ErrInvalidAcceptance
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AcceptanceToken{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return AcceptanceToken{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return AcceptanceToken{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return AcceptanceToken{}, err
			}
			var token AcceptanceToken
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &token); err != nil {
				return AcceptanceToken{}, err
			}
			return token, nil
		}
	}

	var (
		storedBinding nativeattestation.Binding
		storedPurpose string
		expiresAt     time.Time
		closedAt      *time.Time
		verifiedAt    *time.Time
		consumedAt    *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT user_id, native_build_id, native_platform, rtrim(native_device_id_sha256),
		       purpose, expires_at, closed_at, verified_at, consumed_at
		FROM native_acceptance_attestations
		WHERE public_id = $1
		FOR UPDATE
	`, challengeID).Scan(
		&storedBinding.UserID, &storedBinding.BuildID, &storedBinding.Platform,
		&storedBinding.DeviceIDHash, &storedPurpose, &expiresAt,
		&closedAt, &verifiedAt, &consumedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return AcceptanceToken{}, ErrAcceptanceForbidden
	}
	if err != nil {
		return AcceptanceToken{}, err
	}
	storedBinding.Physical = true
	if !sameAcceptanceBinding(storedBinding, binding) || storedPurpose != string(purpose) {
		return AcceptanceToken{}, ErrAcceptanceForbidden
	}
	if !s.now().Before(expiresAt) {
		return AcceptanceToken{}, ErrAcceptanceExpired
	}
	if closedAt != nil || verifiedAt != nil || consumedAt != nil {
		return AcceptanceToken{}, ErrAcceptanceInvalidState
	}
	providerChallenge := nativeattestation.Challenge{
		ID:        challengeID,
		Binding:   binding,
		ExpiresAt: expiresAt,
		ClosedAt:  closedAt,
	}
	if err := s.verifier.Verify(ctx, providerChallenge, proof); err != nil {
		return AcceptanceToken{}, err
	}
	tokenID, err := uuid.NewV7()
	if err != nil {
		return AcceptanceToken{}, err
	}
	now := s.now()
	if _, err := tx.Exec(ctx, `
		UPDATE native_acceptance_attestations
		SET closed_at = $2, verified_at = $2,
		    proof_hash = $3, token_hash = $4
		WHERE public_id = $1 AND closed_at IS NULL AND verified_at IS NULL
	`, challengeID, now, nativeattestation.HashToken(proof), nativeattestation.HashToken(tokenID.String())); err != nil {
		return AcceptanceToken{}, err
	}
	token := AcceptanceToken{
		Value:     tokenID.String(),
		Binding:   binding,
		Purpose:   purpose,
		ExpiresAt: expiresAt,
	}
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(token, httpx.RequestID(ctx))
		if err != nil {
			return AcceptanceToken{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusOK,
			ResponseBody: responseBody,
		}); err != nil {
			return AcceptanceToken{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return AcceptanceToken{}, err
	}
	return token, nil
}

func (s *SQLNativeAcceptanceService) Consume(ctx context.Context, value string, binding nativeattestation.Binding, purpose AcceptancePurpose) error {
	if s == nil || s.pool == nil {
		return ErrAcceptanceForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := s.consumeAcceptanceTx(ctx, tx, value, binding, purpose); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *SQLNativeAcceptanceService) RecordLoginProbe(ctx context.Context, token string, binding nativeattestation.Binding, provider LoginProvider) (LoginProbe, error) {
	if !validAcceptanceBinding(binding) || !validLoginProvider(provider) || s == nil || s.pool == nil {
		return LoginProbe{}, ErrInvalidLoginProbe
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return LoginProbe{}, err
	}
	defer tx.Rollback(ctx)
	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return LoginProbe{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return LoginProbe{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return LoginProbe{}, err
			}
			var probe LoginProbe
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &probe); err != nil {
				return LoginProbe{}, err
			}
			return probe, nil
		}
	}
	attestationID, err := s.consumeAcceptanceTx(ctx, tx, token, binding, AcceptancePurposeLoginProbe)
	if err != nil {
		return LoginProbe{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return LoginProbe{}, err
	}
	verifiedAt := s.now()
	if _, err := tx.Exec(ctx, `
		INSERT INTO native_login_probes (
			public_id, user_id, provider, result, native_acceptance_attestation_id,
			native_build_id, native_platform, native_device_id_sha256, verified_at
		)
		VALUES ($1, $2, $3, 'PASS', $4, $5, $6, $7, $8)
	`, id, binding.UserID, string(provider), attestationID, binding.BuildID, binding.Platform, binding.DeviceIDHash, verifiedAt); err != nil {
		return LoginProbe{}, err
	}
	probe := LoginProbe{ID: id, Binding: binding, Provider: provider, Result: LoginProbePass, VerifiedAt: verifiedAt}
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(probe, httpx.RequestID(ctx))
		if err != nil {
			return LoginProbe{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusCreated,
			ResponseBody: responseBody,
		}); err != nil {
			return LoginProbe{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return LoginProbe{}, err
	}
	return probe, nil
}

func (s *SQLNativeAcceptanceService) VerifyLoginProbe(ctx context.Context, id uuid.UUID, binding nativeattestation.Binding) (LoginProbe, error) {
	if !validAcceptanceBinding(binding) {
		return LoginProbe{}, ErrAcceptanceForbidden
	}
	var (
		provider   string
		result     string
		buildID    string
		platform   string
		deviceHash string
		verifiedAt time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT provider, result, native_build_id, native_platform,
		       rtrim(native_device_id_sha256), verified_at
		FROM native_login_probes
		WHERE public_id = $1 AND user_id = $2
	`, id, binding.UserID).Scan(&provider, &result, &buildID, &platform, &deviceHash, &verifiedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return LoginProbe{}, ErrAcceptanceForbidden
	}
	if err != nil {
		return LoginProbe{}, err
	}
	stored := nativeattestation.Binding{
		UserID: binding.UserID, BuildID: buildID, Platform: platform,
		DeviceIDHash: deviceHash, Physical: true,
	}
	if !sameAcceptanceBinding(stored, binding) {
		return LoginProbe{}, ErrAcceptanceForbidden
	}
	return LoginProbe{ID: id, Binding: binding, Provider: LoginProvider(provider), Result: result, VerifiedAt: verifiedAt}, nil
}

func (s *SQLNativeAcceptanceService) RecordFlowStep(ctx context.Context, token string, binding nativeattestation.Binding, orderID uuid.UUID, step FlowStep) (FlowStepReceipt, error) {
	purpose, ok := purposeForFlowStep(step)
	if !validAcceptanceBinding(binding) || !ok || orderID == uuid.Nil || orderID.Version() != 7 || s == nil || s.pool == nil {
		return FlowStepReceipt{}, ErrInvalidFlowStep
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return FlowStepReceipt{}, err
	}
	defer tx.Rollback(ctx)
	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return FlowStepReceipt{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return FlowStepReceipt{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return FlowStepReceipt{}, err
			}
			var receipt FlowStepReceipt
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &receipt); err != nil {
				return FlowStepReceipt{}, err
			}
			return receipt, nil
		}
	}
	attestationID, err := s.consumeAcceptanceTx(ctx, tx, token, binding, purpose)
	if err != nil {
		return FlowStepReceipt{}, err
	}
	var internalOrderID int64
	if err := tx.QueryRow(ctx, `
		SELECT id
		FROM orders
		WHERE public_id = $1 AND user_id = $2
	`, orderID, binding.UserID).Scan(&internalOrderID); errors.Is(err, pgx.ErrNoRows) {
		return FlowStepReceipt{}, ErrInvalidFlowStep
	} else if err != nil {
		return FlowStepReceipt{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return FlowStepReceipt{}, err
	}
	verifiedAt := s.now()
	if _, err := tx.Exec(ctx, `
		INSERT INTO native_flow_step_receipts (
			public_id, user_id, order_id, native_acceptance_attestation_id, step,
			native_build_id, native_platform, native_device_id_sha256,
			native_is_physical, verified_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, true, $9)
	`, id, binding.UserID, internalOrderID, attestationID, string(step),
		binding.BuildID, binding.Platform, binding.DeviceIDHash, verifiedAt); err != nil {
		return FlowStepReceipt{}, err
	}
	receipt := FlowStepReceipt{ID: id, Binding: binding, OrderID: orderID, Step: step, VerifiedAt: verifiedAt}
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(receipt, httpx.RequestID(ctx))
		if err != nil {
			return FlowStepReceipt{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusCreated,
			ResponseBody: responseBody,
		}); err != nil {
			return FlowStepReceipt{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return FlowStepReceipt{}, err
	}
	return receipt, nil
}

func (s *SQLNativeAcceptanceService) VerifyFlowStep(ctx context.Context, id uuid.UUID, binding nativeattestation.Binding) (FlowStepReceipt, error) {
	if !validAcceptanceBinding(binding) {
		return FlowStepReceipt{}, ErrAcceptanceForbidden
	}
	var (
		orderID    uuid.UUID
		step       string
		buildID    string
		platform   string
		deviceHash string
		verifiedAt time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT o.public_id, r.step, r.native_build_id, r.native_platform,
		       rtrim(r.native_device_id_sha256), r.verified_at
		FROM native_flow_step_receipts r
		JOIN orders o ON o.id = r.order_id
		WHERE r.public_id = $1 AND r.user_id = $2
	`, id, binding.UserID).Scan(&orderID, &step, &buildID, &platform, &deviceHash, &verifiedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return FlowStepReceipt{}, ErrAcceptanceForbidden
	}
	if err != nil {
		return FlowStepReceipt{}, err
	}
	stored := nativeattestation.Binding{
		UserID: binding.UserID, BuildID: buildID, Platform: platform,
		DeviceIDHash: deviceHash, Physical: true,
	}
	if !sameAcceptanceBinding(stored, binding) {
		return FlowStepReceipt{}, ErrAcceptanceForbidden
	}
	return FlowStepReceipt{ID: id, Binding: binding, OrderID: orderID, Step: FlowStep(step), VerifiedAt: verifiedAt}, nil
}

func (s *SQLNativeAcceptanceService) consumeAcceptanceTx(ctx context.Context, tx pgx.Tx, value string, binding nativeattestation.Binding, purpose AcceptancePurpose) (int64, error) {
	if !validAcceptanceBinding(binding) || !validAcceptancePurpose(purpose) {
		return 0, ErrAcceptanceForbidden
	}
	var (
		id            int64
		storedBinding nativeattestation.Binding
		storedPurpose string
		expiresAt     time.Time
		consumedAt    *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT id, user_id, native_build_id, native_platform, rtrim(native_device_id_sha256),
		       purpose, expires_at, consumed_at
		FROM native_acceptance_attestations
		WHERE token_hash = $1
		FOR UPDATE
	`, nativeattestation.HashToken(value)).Scan(
		&id, &storedBinding.UserID, &storedBinding.BuildID, &storedBinding.Platform,
		&storedBinding.DeviceIDHash, &storedPurpose, &expiresAt, &consumedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrAcceptanceForbidden
	}
	if err != nil {
		return 0, err
	}
	storedBinding.Physical = true
	if !sameAcceptanceBinding(storedBinding, binding) || storedPurpose != string(purpose) {
		return 0, ErrAcceptanceForbidden
	}
	if !s.now().Before(expiresAt) {
		return 0, ErrAcceptanceExpired
	}
	if consumedAt != nil {
		return 0, ErrAcceptanceConsumed
	}
	if _, err := tx.Exec(ctx, `
		UPDATE native_acceptance_attestations
		SET consumed_at = $2
		WHERE id = $1 AND consumed_at IS NULL
	`, id, s.now()); err != nil {
		return 0, err
	}
	return id, nil
}
