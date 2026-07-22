package notification

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zhangxiuzi/crystal/backend/internal/platform/providers/storage"
)

func TestUploadConstraints(t *testing.T) {
	now := time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC)
	service := NewUploadService(storage.NewMemoryProvider(), func() time.Time { return now })

	if _, err := service.CreateSlot(context.Background(), 41, UploadInput{
		ContentType:   "image/gif",
		ContentLength: 128,
		SHA256:        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}); !errors.Is(err, ErrInvalidUpload) {
		t.Fatalf("unsupported content type error = %v, want ErrInvalidUpload", err)
	}

	if _, err := service.CreateSlot(context.Background(), 41, UploadInput{
		ContentType:   "image/png",
		ContentLength: 10<<20 + 1,
		SHA256:        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}); !errors.Is(err, ErrInvalidUpload) {
		t.Fatalf("oversized upload error = %v, want ErrInvalidUpload", err)
	}

	if _, err := service.CreateSlot(context.Background(), 41, UploadInput{
		ContentType:   "image/png",
		ContentLength: 128,
		SHA256:        "not-a-sha256",
	}); !errors.Is(err, ErrInvalidUpload) {
		t.Fatalf("invalid sha256 error = %v, want ErrInvalidUpload", err)
	}
}

func TestUploadCompletionRejectsMismatch(t *testing.T) {
	now := time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC)
	provider := storage.NewMemoryProvider()
	service := NewUploadService(provider, func() time.Time { return now })
	slot, err := service.CreateSlot(context.Background(), 41, UploadInput{
		ContentType:   "image/png",
		ContentLength: 128,
		SHA256:        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	if err != nil {
		t.Fatalf("CreateSlot() error = %v", err)
	}

	provider.Put(slot.ObjectKey, storage.ObjectMetadata{
		ContentType:   "image/png",
		ContentLength: 128,
		SHA256:        "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	})
	if _, err := service.Complete(context.Background(), 41, slot.ID); !errors.Is(err, ErrUploadMismatch) {
		t.Fatalf("mismatched object error = %v, want ErrUploadMismatch", err)
	}

	provider.Put(slot.ObjectKey, storage.ObjectMetadata{
		ContentType:   "image/png",
		ContentLength: 128,
		SHA256:        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	if _, err := service.Complete(context.Background(), 99, slot.ID); !errors.Is(err, ErrUploadForbidden) {
		t.Fatalf("foreign user error = %v, want ErrUploadForbidden", err)
	}
}
