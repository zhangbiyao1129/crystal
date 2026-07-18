package notification

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPushTokenOwnership(t *testing.T) {
	now := time.Date(2026, 7, 18, 13, 0, 0, 0, time.UTC)
	service := NewDeviceTokenService(func() time.Time { return now })
	owner := DeviceBinding{
		UserID:       41,
		BuildID:      "ios-preview-20260718",
		Platform:     "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}

	registered, err := service.Register(context.Background(), owner, PushTokenInput{
		Token:    "ExponentPushToken[owner]",
		Platform: "ios",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if !registered.Enabled || registered.UserID != owner.UserID {
		t.Fatalf("registered token = %+v, want enabled owner token", registered)
	}

	foreign := owner
	foreign.UserID = 99
	if _, err := service.Register(context.Background(), foreign, PushTokenInput{
		Token:    "ExponentPushToken[owner]",
		Platform: "ios",
	}); !errors.Is(err, ErrPushTokenForbidden) {
		t.Fatalf("foreign token takeover error = %v, want ErrPushTokenForbidden", err)
	}

	nonPhysical := owner
	nonPhysical.Physical = false
	if _, err := service.Register(context.Background(), nonPhysical, PushTokenInput{
		Token:    "ExponentPushToken[simulator]",
		Platform: "ios",
	}); !errors.Is(err, ErrInvalidPushToken) {
		t.Fatalf("simulator registration error = %v, want ErrInvalidPushToken", err)
	}

	if _, err := service.Register(context.Background(), owner, PushTokenInput{
		Token:    "ExponentPushToken[wrong-platform]",
		Platform: "android",
	}); !errors.Is(err, ErrInvalidPushToken) {
		t.Fatalf("platform mismatch error = %v, want ErrInvalidPushToken", err)
	}

	rotated, err := service.Register(context.Background(), owner, PushTokenInput{
		Token:    "ExponentPushToken[rotated]",
		Platform: "ios",
	})
	if err != nil {
		t.Fatalf("rotate token: %v", err)
	}
	if rotated.ID != registered.ID {
		t.Fatalf("rotated token ID = %s, want existing ID %s", rotated.ID, registered.ID)
	}
	if rotated.Token != "ExponentPushToken[rotated]" {
		t.Fatalf("rotated token = %q", rotated.Token)
	}

	verified, err := service.Verify(context.Background(), owner)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if verified.ID != registered.ID || !verified.Enabled {
		t.Fatalf("verified token = %+v, want rotated enabled token", verified)
	}
}
