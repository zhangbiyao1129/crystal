package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zhangxiuzi/crystal/backend/internal/notification"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

func TestM5SQLPushTokenOwnership(t *testing.T) {
	env := newM4TestEnv(t)
	ctx := context.Background()
	now := time.Date(2026, 7, 18, 13, 30, 0, 0, time.UTC)
	service := notification.NewSQLDeviceTokenService(env.pool, func() time.Time { return now })
	ownerUserID := insertM5UploadUser(t, env, "m5-push-owner")
	foreignUserID := insertM5UploadUser(t, env, "m5-push-foreign")
	owner := notification.DeviceBinding{
		UserID:       ownerUserID,
		BuildID:      "ios-preview-20260718",
		Platform:     "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}

	registered, err := service.Register(ctx, owner, notification.PushTokenInput{
		Token:    "ExponentPushToken[sql-owner]",
		Platform: "ios",
	})
	if err != nil {
		t.Fatalf("register SQL push token: %v", err)
	}

	foreign := owner
	foreign.UserID = foreignUserID
	if _, err := service.Register(ctx, foreign, notification.PushTokenInput{
		Token:    "ExponentPushToken[sql-owner]",
		Platform: "ios",
	}); !errors.Is(err, notification.ErrPushTokenForbidden) {
		t.Fatalf("foreign SQL token takeover error = %v, want ErrPushTokenForbidden", err)
	}

	rotated, err := service.Register(ctx, owner, notification.PushTokenInput{
		Token:    "ExponentPushToken[sql-rotated]",
		Platform: "ios",
	})
	if err != nil {
		t.Fatalf("rotate SQL push token: %v", err)
	}
	if rotated.ID != registered.ID {
		t.Fatalf("rotated SQL token ID = %s, want %s", rotated.ID, registered.ID)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM device_push_tokens"); got != 1 {
		t.Fatalf("device_push_tokens rows = %d, want 1", got)
	}
	if got := queryM4String(t, env.pool, "SELECT token FROM device_push_tokens"); got != "ExponentPushToken[sql-rotated]" {
		t.Fatalf("persisted push token = %q", got)
	}

	verified, err := service.Verify(ctx, owner)
	if err != nil {
		t.Fatalf("verify SQL push token: %v", err)
	}
	if verified.ID != registered.ID || !verified.Enabled {
		t.Fatalf("verified SQL token = %+v, want existing enabled token", verified)
	}
}

func TestM5SQLPushTokenIdempotencyReplaysRegistration(t *testing.T) {
	env := newM4TestEnv(t)
	ctx := context.Background()
	now := time.Date(2026, 7, 18, 13, 30, 0, 0, time.UTC)
	service := notification.NewSQLDeviceTokenService(env.pool, func() time.Time { return now })
	userID := insertM5UploadUser(t, env, "m5-push-idempotency")
	binding := notification.DeviceBinding{
		UserID:       userID,
		BuildID:      "ios-preview-20260718",
		Platform:     "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}
	request := httpx.IdempotencyRequest{
		UserID:      userID,
		Route:       "POST /devices/push-tokens",
		Key:         "m5-push-register-0001",
		RequestHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	registerCtx := httpx.WithIdempotencyRequest(ctx, request)
	input := notification.PushTokenInput{
		Token:    "ExponentPushToken[idempotency]",
		Platform: "ios",
	}
	first, err := service.Register(registerCtx, binding, input)
	if err != nil {
		t.Fatalf("first register push token: %v", err)
	}
	second, err := service.Register(registerCtx, binding, input)
	if err != nil {
		t.Fatalf("replayed register push token: %v", err)
	}
	if second.ID != first.ID || second.Token != first.Token {
		t.Fatalf("replayed push token = %+v, want %+v", second, first)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM device_push_tokens WHERE user_id = $1", userID); got != 1 {
		t.Fatalf("device_push_tokens rows = %d, want 1", got)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*) FROM idempotency_records
		WHERE user_id = $1 AND route = 'POST /devices/push-tokens' AND idempotency_key = 'm5-push-register-0001'
	`, userID); got != 1 {
		t.Fatalf("push token idempotency records = %d, want 1", got)
	}
}
