package notification

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/providers/storage"
)

const MaxUploadBytes int64 = 10 << 20

var (
	ErrInvalidUpload   = errors.New("invalid upload")
	ErrUploadForbidden = errors.New("upload ownership forbidden")
	ErrUploadMismatch  = errors.New("uploaded object metadata mismatch")
	ErrUploadExpired   = errors.New("upload slot expired")
)

type UploadInput struct {
	ContentType   string
	ContentLength int64
	SHA256        string
}

type UploadSlot struct {
	ID            uuid.UUID
	UserID        int64
	ObjectKey     string
	ContentType   string
	ContentLength int64
	SHA256        string
	UploadURL     string
	ExpiresAt     time.Time
}

type UploadFile struct {
	UploadSlot
	UploadedAt time.Time
}

type uploadRecord struct {
	UploadSlot
	uploadedAt *time.Time
}

type UploadService struct {
	mu      sync.Mutex
	storage storage.Provider
	now     func() time.Time
	slots   map[uuid.UUID]*uploadRecord
}

func NewUploadService(provider storage.Provider, now func() time.Time) *UploadService {
	if now == nil {
		now = time.Now
	}
	return &UploadService{
		storage: provider,
		now:     now,
		slots:   make(map[uuid.UUID]*uploadRecord),
	}
}

func (s *UploadService) CreateSlot(ctx context.Context, userID int64, input UploadInput) (UploadSlot, error) {
	if userID <= 0 || !validUploadInput(input) {
		return UploadSlot{}, ErrInvalidUpload
	}
	if s == nil || s.storage == nil {
		return UploadSlot{}, fmt.Errorf("%w: storage provider is required", ErrInvalidUpload)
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
	s.mu.Lock()
	s.slots[slot.ID] = &uploadRecord{UploadSlot: slot}
	s.mu.Unlock()
	return slot, nil
}

func (s *UploadService) Complete(ctx context.Context, userID int64, uploadID uuid.UUID) (UploadFile, error) {
	if userID <= 0 {
		return UploadFile{}, ErrUploadForbidden
	}
	s.mu.Lock()
	record, ok := s.slots[uploadID]
	if !ok {
		s.mu.Unlock()
		return UploadFile{}, ErrUploadForbidden
	}
	if record.UserID != userID {
		s.mu.Unlock()
		return UploadFile{}, ErrUploadForbidden
	}
	if record.uploadedAt != nil {
		file := uploadFile(record)
		s.mu.Unlock()
		return file, nil
	}
	now := s.now()
	if !now.Before(record.ExpiresAt) {
		s.mu.Unlock()
		return UploadFile{}, ErrUploadExpired
	}
	slot := record.UploadSlot
	s.mu.Unlock()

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

	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok = s.slots[uploadID]
	if !ok || record.UserID != userID {
		return UploadFile{}, ErrUploadForbidden
	}
	if record.uploadedAt == nil {
		uploadedAt := s.now()
		record.uploadedAt = &uploadedAt
	}
	return uploadFile(record), nil
}

func uploadFile(record *uploadRecord) UploadFile {
	file := UploadFile{
		UploadSlot: record.UploadSlot,
	}
	if record.uploadedAt != nil {
		file.UploadedAt = *record.uploadedAt
	}
	return file
}

func validUploadInput(input UploadInput) bool {
	switch input.ContentType {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return false
	}
	if input.ContentLength < 1 || input.ContentLength > MaxUploadBytes {
		return false
	}
	if len(input.SHA256) != sha256.Size*2 || strings.ToLower(input.SHA256) != input.SHA256 {
		return false
	}
	_, err := hex.DecodeString(input.SHA256)
	return err == nil
}
