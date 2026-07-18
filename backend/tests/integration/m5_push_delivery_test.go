package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
	"github.com/zhangxiuzi/crystal/backend/internal/notification"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

func TestM5SQLPushDeliveryAndDeviceConfirmation(t *testing.T) {
	env := newM4TestEnv(t)
	applyM5NativeAcceptanceMigration(t, env)
	ctx := context.Background()
	now := time.Date(2026, 7, 18, 16, 45, 0, 0, time.UTC)
	tokenService := notification.NewSQLDeviceTokenService(env.pool, func() time.Time { return now })
	acceptanceService := notification.NewSQLNativeAcceptanceService(env.pool, m5AcceptanceVerifier{}, func() time.Time { return now })
	deliveryService := notification.NewSQLPushDeliveryService(env.pool, acceptanceService, func() time.Time { return now })
	fixture := seedM4Fixture(t, env.pool, 1)
	_, orderID := insertM4Order(t, env.pool, fixture, "pending_payment", 100)
	binding := nativeattestation.Binding{
		UserID:       fixture.userID,
		BuildID:      "ios-preview-20260718",
		Platform:     "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}
	deviceToken, err := tokenService.Register(ctx, notification.DeviceBinding{
		UserID: fixture.userID, BuildID: binding.BuildID, Platform: binding.Platform,
		DeviceIDHash: binding.DeviceIDHash, Physical: binding.Physical,
	}, notification.PushTokenInput{Token: "ExponentPushToken[delivery]", Platform: "ios"})
	if err != nil {
		t.Fatalf("register delivery token: %v", err)
	}

	delivery, err := deliveryService.RecordDelivery(ctx, notification.PushDeliveryInput{
		UserID:            fixture.userID,
		OrderID:           orderID,
		Binding:           binding,
		DeviceTokenID:     deviceToken.ID,
		ExpoTicketID:      "ticket-sql-1",
		ExpoTicketStatus:  notification.PushStatusOK,
		ExpoReceiptID:     "receipt-sql-1",
		ExpoReceiptStatus: notification.PushStatusOK,
	})
	if err != nil {
		t.Fatalf("record SQL delivery: %v", err)
	}
	if _, err := deliveryService.VerifyDelivery(ctx, delivery.ID, binding); !errors.Is(err, notification.ErrPushDeliveryInvalidState) {
		t.Fatalf("unconfirmed SQL delivery error = %v, want ErrPushDeliveryInvalidState", err)
	}

	challenge, err := acceptanceService.IssueChallenge(ctx, binding, notification.AcceptancePurposePushDeliveryConfirm)
	if err != nil {
		t.Fatalf("delivery acceptance challenge: %v", err)
	}
	acceptanceToken, err := acceptanceService.Verify(ctx, challenge.ID, binding, notification.AcceptancePurposePushDeliveryConfirm, "delivery-proof")
	if err != nil {
		t.Fatalf("delivery acceptance verification: %v", err)
	}
	confirmRequest := httpx.IdempotencyRequest{
		UserID:      fixture.userID,
		Route:       "POST /devices/push-deliveries/" + delivery.ID.String() + "/confirm",
		Key:         "m5-push-confirm-0001",
		RequestHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	confirmCtx := httpx.WithIdempotencyRequest(ctx, confirmRequest)
	if err := deliveryService.ConfirmDevice(confirmCtx, delivery.ID, orderID, binding, acceptanceToken.Value); err != nil {
		t.Fatalf("confirm SQL delivery: %v", err)
	}
	if err := deliveryService.ConfirmDevice(confirmCtx, delivery.ID, orderID, binding, acceptanceToken.Value); err != nil {
		t.Fatalf("replayed confirm SQL delivery: %v", err)
	}
	verified, err := deliveryService.VerifyDelivery(ctx, delivery.ID, binding)
	if err != nil {
		t.Fatalf("verify SQL delivered notification: %v", err)
	}
	if !verified.Delivered || !verified.DeviceConfirmed {
		t.Fatalf("verified SQL delivery = %+v, want delivered and device confirmed", verified)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM push_delivery_receipts WHERE delivered_at IS NOT NULL"); got != 1 {
		t.Fatalf("delivered SQL rows = %d, want 1", got)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*) FROM idempotency_records
		WHERE user_id = $1 AND route = $2 AND idempotency_key = 'm5-push-confirm-0001'
	`, fixture.userID, confirmRequest.Route); got != 1 {
		t.Fatalf("push delivery idempotency records = %d, want 1", got)
	}
}
