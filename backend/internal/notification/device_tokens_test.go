package notification

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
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

func TestPushDeliveryReceiptVerification(t *testing.T) {
	now := time.Date(2026, 7, 18, 16, 0, 0, 0, time.UTC)
	acceptance := NewNativeAcceptanceService(acceptanceTestVerifier{}, func() time.Time { return now })
	service := NewPushDeliveryService(acceptance, func() time.Time { return now })
	binding := acceptanceTestBinding()
	orderID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	delivery, err := service.RecordDelivery(context.Background(), PushDeliveryInput{
		UserID:            binding.UserID,
		OrderID:           orderID,
		Binding:           binding,
		DeviceTokenID:     uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd"),
		ExpoTicketID:      "ticket-1",
		ExpoTicketStatus:  PushStatusOK,
		ExpoReceiptID:     "receipt-1",
		ExpoReceiptStatus: PushStatusOK,
	})
	if err != nil {
		t.Fatalf("record delivery: %v", err)
	}
	if _, err := service.VerifyDelivery(context.Background(), delivery.ID, binding); !errors.Is(err, ErrPushDeliveryInvalidState) {
		t.Fatalf("unconfirmed delivery error = %v, want ErrPushDeliveryInvalidState", err)
	}

	challenge, err := acceptance.IssueChallenge(context.Background(), binding, AcceptancePurposePushDeliveryConfirm)
	if err != nil {
		t.Fatalf("delivery acceptance challenge: %v", err)
	}
	token, err := acceptance.Verify(context.Background(), challenge.ID, binding, AcceptancePurposePushDeliveryConfirm, "proof-value")
	if err != nil {
		t.Fatalf("delivery acceptance verification: %v", err)
	}
	if err := service.ConfirmDevice(context.Background(), delivery.ID, orderID, binding, token.Value); err != nil {
		t.Fatalf("confirm device delivery: %v", err)
	}
	verified, err := service.VerifyDelivery(context.Background(), delivery.ID, binding)
	if err != nil {
		t.Fatalf("verify delivered notification: %v", err)
	}
	if !verified.Delivered || !verified.DeviceConfirmed {
		t.Fatalf("verified delivery = %+v, want delivered and device confirmed", verified)
	}
}

func TestPushDeviceConfirmation(t *testing.T) {
	now := time.Date(2026, 7, 18, 16, 30, 0, 0, time.UTC)
	acceptance := NewNativeAcceptanceService(acceptanceTestVerifier{}, func() time.Time { return now })
	service := NewPushDeliveryService(acceptance, func() time.Time { return now })
	binding := acceptanceTestBinding()
	orderID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	delivery, err := service.RecordDelivery(context.Background(), PushDeliveryInput{
		UserID:            binding.UserID,
		OrderID:           orderID,
		Binding:           binding,
		DeviceTokenID:     uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abe"),
		ExpoTicketID:      "ticket-2",
		ExpoTicketStatus:  PushStatusOK,
		ExpoReceiptID:     "receipt-2",
		ExpoReceiptStatus: PushStatusOK,
	})
	if err != nil {
		t.Fatalf("record delivery: %v", err)
	}
	foreign := binding
	foreign.UserID++
	if err := service.ConfirmDevice(context.Background(), delivery.ID, orderID, foreign, "not-a-token"); !errors.Is(err, ErrPushDeliveryForbidden) {
		t.Fatalf("foreign confirmation error = %v, want ErrPushDeliveryForbidden", err)
	}
}
