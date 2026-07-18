package notification

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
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
	if err := tx.Commit(ctx); err != nil {
		return AcceptanceToken{}, err
	}
	return AcceptanceToken{
		Value:     tokenID.String(),
		Binding:   binding,
		Purpose:   purpose,
		ExpiresAt: expiresAt,
	}, nil
}

func (s *SQLNativeAcceptanceService) Consume(ctx context.Context, value string, binding nativeattestation.Binding, purpose AcceptancePurpose) error {
	if !validAcceptanceBinding(binding) || !validAcceptancePurpose(purpose) {
		return ErrAcceptanceForbidden
	}
	if s == nil || s.pool == nil {
		return ErrAcceptanceForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var (
		storedBinding nativeattestation.Binding
		storedPurpose string
		expiresAt     time.Time
		consumedAt    *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT user_id, native_build_id, native_platform, rtrim(native_device_id_sha256),
		       purpose, expires_at, consumed_at
		FROM native_acceptance_attestations
		WHERE token_hash = $1
		FOR UPDATE
	`, nativeattestation.HashToken(value)).Scan(
		&storedBinding.UserID, &storedBinding.BuildID, &storedBinding.Platform,
		&storedBinding.DeviceIDHash, &storedPurpose, &expiresAt, &consumedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAcceptanceForbidden
	}
	if err != nil {
		return err
	}
	storedBinding.Physical = true
	if !sameAcceptanceBinding(storedBinding, binding) || storedPurpose != string(purpose) {
		return ErrAcceptanceForbidden
	}
	if !s.now().Before(expiresAt) {
		return ErrAcceptanceExpired
	}
	if consumedAt != nil {
		return ErrAcceptanceConsumed
	}
	if _, err := tx.Exec(ctx, `
		UPDATE native_acceptance_attestations
		SET consumed_at = $2
		WHERE token_hash = $1 AND consumed_at IS NULL
	`, nativeattestation.HashToken(value), s.now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
