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
	"github.com/zhangxiuzi/crystal/backend/internal/platform/providers/storage"
)

type SQLUploadService struct {
	pool    *pgxpool.Pool
	storage storage.Provider
	now     func() time.Time
}

func NewSQLUploadService(pool *pgxpool.Pool, provider storage.Provider, now func() time.Time) *SQLUploadService {
	if now == nil {
		now = time.Now
	}
	return &SQLUploadService{pool: pool, storage: provider, now: now}
}

func (s *SQLUploadService) CreateSlot(ctx context.Context, userID int64, input UploadInput) (UploadSlot, error) {
	if userID <= 0 || !validUploadInput(input) {
		return UploadSlot{}, ErrInvalidUpload
	}
	if s == nil || s.pool == nil || s.storage == nil {
		return UploadSlot{}, fmt.Errorf("%w: upload dependencies are required", ErrInvalidUpload)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UploadSlot{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return UploadSlot{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return UploadSlot{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return UploadSlot{}, err
			}
			var slot UploadSlot
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &slot); err != nil {
				return UploadSlot{}, err
			}
			return slot, nil
		}
	}

	id, err := uuid.NewV7()
	if err != nil {
		return UploadSlot{}, err
	}
	now := s.now()
	slot := UploadSlot{
		ID:            id,
		UserID:        userID,
		ObjectKey:     fmt.Sprintf("users/%d/uploads/%s", userID, id),
		ContentType:   input.ContentType,
		ContentLength: input.ContentLength,
		SHA256:        input.SHA256,
		ExpiresAt:     now.Add(15 * time.Minute),
	}
	slot.UploadURL, err = s.storage.PresignPut(ctx, slot.ObjectKey, storage.ObjectMetadata{
		ContentType:   slot.ContentType,
		ContentLength: slot.ContentLength,
		SHA256:        slot.SHA256,
	})
	if err != nil {
		return UploadSlot{}, err
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO uploaded_files (
			public_id, user_id, object_key, content_type, content_length, sha256, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING public_id, user_id, object_key, content_type, content_length, sha256, expires_at
	`, slot.ID, slot.UserID, slot.ObjectKey, slot.ContentType, slot.ContentLength, slot.SHA256, slot.ExpiresAt).Scan(
		&slot.ID, &slot.UserID, &slot.ObjectKey, &slot.ContentType,
		&slot.ContentLength, &slot.SHA256, &slot.ExpiresAt,
	); err != nil {
		return UploadSlot{}, err
	}

	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(slot, httpx.RequestID(ctx))
		if err != nil {
			return UploadSlot{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusCreated,
			ResponseBody: responseBody,
		}); err != nil {
			return UploadSlot{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return UploadSlot{}, err
	}
	return slot, nil
}

func (s *SQLUploadService) Complete(ctx context.Context, userID int64, uploadID uuid.UUID) (UploadFile, error) {
	if userID <= 0 {
		return UploadFile{}, ErrUploadForbidden
	}
	if s == nil || s.pool == nil || s.storage == nil {
		return UploadFile{}, fmt.Errorf("%w: upload dependencies are required", ErrUploadMismatch)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UploadFile{}, err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return UploadFile{}, err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return UploadFile{}, err
		}
		if found {
			if err := httpx.ReplayOrConflict(record, request.RequestHash); err != nil {
				return UploadFile{}, err
			}
			var file UploadFile
			if err := httpx.DecodeEnvelopeData(record.ResponseBody, &file); err != nil {
				return UploadFile{}, err
			}
			return file, nil
		}
	}

	var (
		slot       UploadSlot
		status     string
		uploadedAt *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT public_id, user_id, object_key, content_type, content_length, sha256,
		       expires_at, status, uploaded_at
		FROM uploaded_files
		WHERE public_id = $1
		FOR UPDATE
	`, uploadID).Scan(
		&slot.ID, &slot.UserID, &slot.ObjectKey, &slot.ContentType,
		&slot.ContentLength, &slot.SHA256, &slot.ExpiresAt, &status, &uploadedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && slot.UserID != userID) {
		return UploadFile{}, ErrUploadForbidden
	}
	if err != nil {
		return UploadFile{}, err
	}
	if status == "uploaded" && uploadedAt != nil {
		file := UploadFile{UploadSlot: slot, UploadedAt: *uploadedAt}
		if hasIdempotency {
			responseBody, err := httpx.MarshalEnvelope(file, httpx.RequestID(ctx))
			if err != nil {
				return UploadFile{}, err
			}
			if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
				RequestHash:  request.RequestHash,
				ResponseCode: http.StatusOK,
				ResponseBody: responseBody,
			}); err != nil {
				return UploadFile{}, err
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return UploadFile{}, err
		}
		return file, nil
	}
	if status != "pending" {
		return UploadFile{}, ErrUploadMismatch
	}
	if !s.now().Before(slot.ExpiresAt) {
		return UploadFile{}, ErrUploadExpired
	}

	metadata, err := s.storage.Head(ctx, slot.ObjectKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return UploadFile{}, ErrUploadMismatch
		}
		return UploadFile{}, err
	}
	if metadata != (storage.ObjectMetadata{
		ContentType:   slot.ContentType,
		ContentLength: slot.ContentLength,
		SHA256:        slot.SHA256,
	}) {
		return UploadFile{}, ErrUploadMismatch
	}

	uploadedAt = timePtr(s.now())
	if _, err := tx.Exec(ctx, `
		UPDATE uploaded_files
		SET status = 'uploaded', uploaded_at = $2
		WHERE public_id = $1 AND user_id = $3 AND status = 'pending'
	`, uploadID, *uploadedAt, userID); err != nil {
		return UploadFile{}, err
	}
	file := UploadFile{UploadSlot: slot, UploadedAt: *uploadedAt}
	if hasIdempotency {
		responseBody, err := httpx.MarshalEnvelope(file, httpx.RequestID(ctx))
		if err != nil {
			return UploadFile{}, err
		}
		if err := httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
			RequestHash:  request.RequestHash,
			ResponseCode: http.StatusOK,
			ResponseBody: responseBody,
		}); err != nil {
			return UploadFile{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return UploadFile{}, err
	}
	return file, nil
}

func timePtr(value time.Time) *time.Time {
	return &value
}
