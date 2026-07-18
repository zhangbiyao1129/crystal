package nativeattestation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type SQLService struct {
	pool     *pgxpool.Pool
	verifier Verifier
	now      func() time.Time
}

func NewSQLService(pool *pgxpool.Pool, verifier Verifier, now func() time.Time) *SQLService {
	if now == nil {
		now = time.Now
	}
	return &SQLService{pool: pool, verifier: verifier, now: now}
}

func (s *SQLService) IssueChallenge(ctx context.Context, binding Binding) (Challenge, error) {
	if err := validateBinding(binding); err != nil {
		return Challenge{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Challenge{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return Challenge{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return Challenge{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return Challenge{}, err
			}
			var response ChallengeResponse
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &response); err != nil {
				return Challenge{}, err
			}
			expiresAt, err := time.Parse(time.RFC3339, response.ExpiresAt)
			if err != nil {
				return Challenge{}, err
			}
			return Challenge{
				ID:        response.ID,
				Secret:    response.Challenge,
				Binding:   binding,
				ExpiresAt: expiresAt,
			}, nil
		}
	}

	now := s.now()
	if _, err := tx.Exec(ctx, `
		UPDATE native_attestations
		SET closed_at = $5
		WHERE user_id = $1
		  AND native_build_id = $2
		  AND native_platform = $3
		  AND native_device_id_hash = $4
		  AND closed_at IS NULL
	`, binding.UserID, binding.BuildID, binding.Platform, binding.DeviceIDHash, now); err != nil {
		return Challenge{}, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return Challenge{}, err
	}
	challenge := Challenge{
		ID:        id,
		Secret:    id.String(),
		Binding:   binding,
		ExpiresAt: now.Add(5 * time.Minute),
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO native_attestations (
			public_id, user_id, native_build_id, native_platform, native_device_id_hash,
			challenge_hash, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, challenge.ID, binding.UserID, binding.BuildID, binding.Platform, binding.DeviceIDHash,
		HashToken(challenge.Secret), challenge.ExpiresAt); err != nil {
		return Challenge{}, err
	}
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(ChallengeResponse{
			ID:        challenge.ID,
			Challenge: challenge.Secret,
			ExpiresAt: challenge.ExpiresAt.UTC().Format(time.RFC3339),
		}, httpx.RequestID(ctx))
		if err != nil {
			return Challenge{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: 201,
			ResponseBody: responseBody,
		}); err != nil {
			return Challenge{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Challenge{}, err
	}
	return challenge, nil
}

func (s *SQLService) Verify(ctx context.Context, challengeID uuid.UUID, binding Binding, proof string) (Token, error) {
	if err := validateBinding(binding); err != nil {
		return Token{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Token{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return Token{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return Token{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return Token{}, err
			}
			var response TokenResponse
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &response); err != nil {
				return Token{}, err
			}
			return Token{
				Value:     response.Attestation,
				Binding:   binding,
				ExpiresAt: response.ExpiresAt,
			}, nil
		}
	}

	var storedBinding Binding
	var expiresAt time.Time
	var closedAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT user_id, native_build_id, native_platform, rtrim(native_device_id_hash), expires_at, closed_at
		FROM native_attestations
		WHERE public_id = $1
		FOR UPDATE
	`, challengeID).Scan(
		&storedBinding.UserID,
		&storedBinding.BuildID,
		&storedBinding.Platform,
		&storedBinding.DeviceIDHash,
		&expiresAt,
		&closedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Token{}, ErrForbidden
	}
	if err != nil {
		return Token{}, err
	}
	storedBinding.Physical = true
	if !sameBinding(storedBinding, binding) {
		return Token{}, ErrForbidden
	}
	if !s.now().Before(expiresAt) {
		return Token{}, ErrExpired
	}
	if closedAt != nil {
		return Token{}, ErrInvalidState
	}
	if s.verifier == nil {
		return Token{}, fmt.Errorf("%w: verifier is required", ErrInvalidProof)
	}
	challenge := Challenge{
		ID:        challengeID,
		Binding:   binding,
		ExpiresAt: expiresAt,
		ClosedAt:  closedAt,
	}
	if err := s.verifier.Verify(ctx, challenge, proof); err != nil {
		return Token{}, err
	}

	now := s.now()
	tokenID, err := uuid.NewV7()
	if err != nil {
		return Token{}, err
	}
	token := Token{
		Value:     tokenID.String(),
		Binding:   binding,
		ExpiresAt: now.Add(30 * time.Minute),
	}
	if _, err := tx.Exec(ctx, `
		UPDATE native_attestations
		SET closed_at = $2,
		    verified_at = $2,
		    verified_proof_hash = $3,
		    attestation_token_hash = $4
		WHERE public_id = $1 AND closed_at IS NULL
	`, challengeID, now, HashToken(proof), HashToken(token.Value)); err != nil {
		return Token{}, err
	}
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(TokenResponse{
			Attestation: token.Value,
			ExpiresAt:   token.ExpiresAt,
		}, httpx.RequestID(ctx))
		if err != nil {
			return Token{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: 200,
			ResponseBody: responseBody,
		}); err != nil {
			return Token{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Token{}, err
	}
	return token, nil
}

func (s *SQLService) ConsumeTx(ctx context.Context, tx pgx.Tx, value string, binding Binding, quoteID uuid.UUID) error {
	if err := validateBinding(binding); err != nil {
		return err
	}
	if quoteID.Version() != 7 {
		return ErrInvalidState
	}

	var storedBinding Binding
	var expiresAt time.Time
	var consumedAt *time.Time
	err := tx.QueryRow(ctx, `
		SELECT user_id, native_build_id, native_platform, rtrim(native_device_id_hash), expires_at, consumed_at
		FROM native_attestations
		WHERE attestation_token_hash = $1
		FOR UPDATE
	`, HashToken(value)).Scan(
		&storedBinding.UserID,
		&storedBinding.BuildID,
		&storedBinding.Platform,
		&storedBinding.DeviceIDHash,
		&expiresAt,
		&consumedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}
	storedBinding.Physical = true
	if !sameBinding(storedBinding, binding) {
		return ErrForbidden
	}
	if !s.now().Before(expiresAt) {
		return ErrExpired
	}
	if consumedAt != nil {
		return ErrAlreadyConsumed
	}
	now := s.now()
	tag, err := tx.Exec(ctx, `
		UPDATE native_attestations
		SET checkout_quote_public_id = $2,
		    checkout_quote_kind = 'checkout',
		    consumed_at = $3,
		    closed_at = $3
		WHERE attestation_token_hash = $1
		  AND consumed_at IS NULL
	`, HashToken(value), quoteID, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrAlreadyConsumed
	}
	return nil
}
