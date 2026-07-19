package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/notification"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/providers/storage"
)

func TestM5SQLUploadLifecycle(t *testing.T) {
	env := newM4TestEnv(t)
	ctx := context.Background()
	now := time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC)
	provider := storage.NewMemoryProvider()
	service := notification.NewSQLUploadService(env.pool, provider, func() time.Time { return now })

	userID := insertM5UploadUser(t, env, "m5-upload-owner")
	foreignUserID := insertM5UploadUser(t, env, "m5-upload-foreign")
	slot, err := service.CreateSlot(ctx, userID, notification.UploadInput{
		ContentType:   "image/png",
		ContentLength: 128,
		SHA256:        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	if err != nil {
		t.Fatalf("create upload slot: %v", err)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM uploaded_files WHERE status = 'pending'"); got != 1 {
		t.Fatalf("pending upload rows = %d, want 1", got)
	}

	provider.Put(slot.ObjectKey, storage.ObjectMetadata{
		ContentType:   "image/png",
		ContentLength: 128,
		SHA256:        "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	})
	if _, err := service.Complete(ctx, userID, slot.ID); !errors.Is(err, notification.ErrUploadMismatch) {
		t.Fatalf("mismatched upload error = %v, want ErrUploadMismatch", err)
	}
	if _, err := service.Complete(ctx, foreignUserID, slot.ID); !errors.Is(err, notification.ErrUploadForbidden) {
		t.Fatalf("foreign upload error = %v, want ErrUploadForbidden", err)
	}

	provider.Put(slot.ObjectKey, storage.ObjectMetadata{
		ContentType:   "image/png",
		ContentLength: 128,
		SHA256:        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	file, err := service.Complete(ctx, userID, slot.ID)
	if err != nil {
		t.Fatalf("complete upload: %v", err)
	}
	if file.UploadedAt.IsZero() {
		t.Fatal("completed upload is missing uploaded_at")
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM uploaded_files WHERE status = 'uploaded' AND uploaded_at IS NOT NULL"); got != 1 {
		t.Fatalf("uploaded rows = %d, want 1", got)
	}

	expired, err := service.CreateSlot(ctx, userID, notification.UploadInput{
		ContentType:   "image/webp",
		ContentLength: 64,
		SHA256:        "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
	})
	if err != nil {
		t.Fatalf("create expiring upload slot: %v", err)
	}
	if _, err := env.pool.Exec(ctx, "UPDATE uploaded_files SET expires_at = $2 WHERE public_id = $1", expired.ID, now.Add(-time.Second)); err != nil {
		t.Fatalf("expire upload slot: %v", err)
	}
	if _, err := service.Complete(ctx, userID, expired.ID); !errors.Is(err, notification.ErrUploadExpired) {
		t.Fatalf("expired upload error = %v, want ErrUploadExpired", err)
	}
}

func TestM5SQLUploadIdempotencyReplaysCreateAndComplete(t *testing.T) {
	env := newM4TestEnv(t)
	ctx := context.Background()
	now := time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC)
	provider := storage.NewMemoryProvider()
	service := notification.NewSQLUploadService(env.pool, provider, func() time.Time { return now })
	userID := insertM5UploadUser(t, env, "m5-upload-idempotency")
	request := httpx.IdempotencyRequest{
		UserID:      userID,
		Route:       "POST /uploads/presign",
		Key:         "m5-upload-create-0001",
		RequestHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	createCtx := httpx.WithIdempotencyRequest(ctx, request)
	input := notification.UploadInput{
		ContentType:   "image/png",
		ContentLength: 128,
		SHA256:        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	first, err := service.CreateSlot(createCtx, userID, input)
	if err != nil {
		t.Fatalf("first create upload slot: %v", err)
	}
	second, err := service.CreateSlot(createCtx, userID, input)
	if err != nil {
		t.Fatalf("replayed create upload slot: %v", err)
	}
	if second.ID != first.ID || second.ObjectKey != first.ObjectKey {
		t.Fatalf("replayed create = %#v, want %#v", second, first)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM uploaded_files WHERE user_id = $1", userID); got != 1 {
		t.Fatalf("uploaded file rows = %d, want 1", got)
	}

	provider.Put(first.ObjectKey, storage.ObjectMetadata{
		ContentType:   input.ContentType,
		ContentLength: input.ContentLength,
		SHA256:        input.SHA256,
	})
	completeRequest := httpx.IdempotencyRequest{
		UserID:      userID,
		Route:       "POST /uploads/" + first.ID.String() + "/complete",
		Key:         "m5-upload-complete-0001",
		RequestHash: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	}
	completeCtx := httpx.WithIdempotencyRequest(ctx, completeRequest)
	firstFile, err := service.Complete(completeCtx, userID, first.ID)
	if err != nil {
		t.Fatalf("first complete upload: %v", err)
	}
	secondFile, err := service.Complete(completeCtx, userID, first.ID)
	if err != nil {
		t.Fatalf("replayed complete upload: %v", err)
	}
	if secondFile.ID != firstFile.ID || !secondFile.UploadedAt.Equal(firstFile.UploadedAt) {
		t.Fatalf("replayed complete = %#v, want %#v", secondFile, firstFile)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM uploaded_files WHERE user_id = $1 AND status = 'uploaded'", userID); got != 1 {
		t.Fatalf("uploaded file rows = %d, want 1", got)
	}
}

func insertM5UploadUser(t *testing.T, env *m4TestEnv, clerkUserID string) int64 {
	t.Helper()
	var userID int64
	if err := env.pool.QueryRow(context.Background(), `
		INSERT INTO users (public_id, clerk_user_id)
		VALUES ($1, $2)
		RETURNING id
	`, uuid.Must(uuid.NewV7()), clerkUserID).Scan(&userID); err != nil {
		t.Fatalf("insert upload user %s: %v", clerkUserID, err)
	}
	return userID
}
