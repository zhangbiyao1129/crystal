package notification

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type SQLPushDeliveryService struct {
	pool       *pgxpool.Pool
	acceptance *SQLNativeAcceptanceService
	now        func() time.Time
}

func NewSQLPushDeliveryService(pool *pgxpool.Pool, acceptance *SQLNativeAcceptanceService, now func() time.Time) *SQLPushDeliveryService {
	if now == nil {
		now = time.Now
	}
	return &SQLPushDeliveryService{pool: pool, acceptance: acceptance, now: now}
}

func (s *SQLPushDeliveryService) RecordDelivery(ctx context.Context, input PushDeliveryInput) (PushDelivery, error) {
	if !validSQLPushDeliveryInput(input) || s == nil || s.pool == nil {
		return PushDelivery{}, ErrPushDeliveryForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return PushDelivery{}, err
	}
	defer tx.Rollback(ctx)

	var (
		internalTokenID int64
		tokenUserID     int64
		tokenBuildID    string
		tokenPlatform   string
		tokenDeviceHash string
		tokenEnabled    bool
	)
	err = tx.QueryRow(ctx, `
		SELECT id, user_id, native_build_id, platform,
		       rtrim(native_device_id_sha256), enabled
		FROM device_push_tokens
		WHERE public_id = $1 AND native_is_physical
		FOR UPDATE
	`, input.DeviceTokenID).Scan(
		&internalTokenID, &tokenUserID, &tokenBuildID, &tokenPlatform,
		&tokenDeviceHash, &tokenEnabled,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PushDelivery{}, ErrPushDeliveryForbidden
	}
	if err != nil {
		return PushDelivery{}, err
	}
	if tokenUserID != input.UserID || !tokenEnabled ||
		tokenBuildID != input.Binding.BuildID || tokenPlatform != input.Binding.Platform ||
		tokenDeviceHash != input.Binding.DeviceIDHash {
		return PushDelivery{}, ErrPushDeliveryForbidden
	}

	var internalOrderID int64
	if err := tx.QueryRow(ctx, `
		SELECT id FROM orders WHERE public_id = $1 AND user_id = $2
	`, input.OrderID, input.UserID).Scan(&internalOrderID); errors.Is(err, pgx.ErrNoRows) {
		return PushDelivery{}, ErrPushDeliveryForbidden
	} else if err != nil {
		return PushDelivery{}, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return PushDelivery{}, err
	}
	createdAt := s.now()
	if _, err := tx.Exec(ctx, `
		INSERT INTO push_delivery_receipts (
			public_id, user_id, order_id, device_push_token_id,
			native_build_id, native_platform, native_device_id_sha256,
			expo_ticket_id, expo_receipt_id, ticket_status, receipt_status, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10, $11, $12)
	`, id, input.UserID, internalOrderID, internalTokenID, input.Binding.BuildID,
		input.Binding.Platform, input.Binding.DeviceIDHash, input.ExpoTicketID,
		input.ExpoReceiptID, string(input.ExpoTicketStatus), string(input.ExpoReceiptStatus), createdAt); err != nil {
		return PushDelivery{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return PushDelivery{}, err
	}
	return PushDelivery{
		ID: id, UserID: input.UserID, OrderID: input.OrderID, Binding: input.Binding,
		DeviceTokenID: input.DeviceTokenID, ExpoTicketID: input.ExpoTicketID,
		ExpoTicketStatus: input.ExpoTicketStatus, ExpoReceiptID: input.ExpoReceiptID,
		ExpoReceiptStatus: input.ExpoReceiptStatus, CreatedAt: createdAt,
	}, nil
}

func (s *SQLPushDeliveryService) ConfirmDevice(ctx context.Context, deliveryID, orderID uuid.UUID, binding nativeattestation.Binding, acceptanceToken string) error {
	if !validAcceptanceBinding(binding) || orderID == uuid.Nil || orderID.Version() != 7 || s == nil || s.pool == nil || s.acceptance == nil {
		return ErrPushDeliveryForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	request, hasIdempotency := httpx.IdempotencyRequestFromContext(ctx)
	if hasIdempotency {
		if err := httpx.LockIdempotencyKey(ctx, tx, request.UserID, request.Route, request.Key); err != nil {
			return err
		}
		record, found, err := httpx.LookupIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key)
		if err != nil {
			return err
		}
		if found {
			return httpx.ReplayOrConflict(record, request.RequestHash)
		}
	}

	var (
		userID           int64
		storedOrderID    uuid.UUID
		ticketStatus     string
		receiptStatus    string
		storedBuildID    string
		storedPlatform   string
		storedDeviceHash string
		confirmedAt      *time.Time
		deliveredAt      *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT r.user_id, o.public_id, r.ticket_status, r.receipt_status,
		       r.native_build_id, r.native_platform, rtrim(r.native_device_id_sha256),
		       r.device_confirmed_at, r.delivered_at
		FROM push_delivery_receipts r
		JOIN orders o ON o.id = r.order_id
		WHERE r.public_id = $1
		FOR UPDATE
	`, deliveryID).Scan(
		&userID, &storedOrderID, &ticketStatus, &receiptStatus,
		&storedBuildID, &storedPlatform, &storedDeviceHash, &confirmedAt, &deliveredAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPushDeliveryForbidden
	}
	if err != nil {
		return err
	}
	storedBinding := nativeattestation.Binding{
		UserID: userID, BuildID: storedBuildID, Platform: storedPlatform,
		DeviceIDHash: storedDeviceHash, Physical: true,
	}
	if storedOrderID != orderID || !sameAcceptanceBinding(storedBinding, binding) {
		return ErrPushDeliveryForbidden
	}
	if confirmedAt != nil {
		if err := savePushDeliveryIdempotency(ctx, tx, request, hasIdempotency, PushDeliveryVerificationResponse{
			OrderID: orderID, TicketStatus: PushStatus(ticketStatus), ReceiptStatus: PushStatus(receiptStatus),
			DeviceConfirmed: true, Delivered: deliveredAt != nil,
			AppBuildID: storedBuildID, Platform: storedPlatform, DeviceIDSHA256: storedDeviceHash,
		}); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if _, err := s.acceptance.consumeAcceptanceTx(ctx, tx, acceptanceToken, binding, AcceptancePurposePushDeliveryConfirm); err != nil {
		return err
	}
	now := s.now()
	var nextDeliveredAt any
	if ticketStatus == string(PushStatusOK) && receiptStatus == string(PushStatusOK) {
		nextDeliveredAt = now
	}
	if _, err := tx.Exec(ctx, `
		UPDATE push_delivery_receipts
		SET device_confirmed_at = $2, delivered_at = $3
		WHERE public_id = $1 AND device_confirmed_at IS NULL
	`, deliveryID, now, nextDeliveredAt); err != nil {
		return err
	}
	if err := savePushDeliveryIdempotency(ctx, tx, request, hasIdempotency, PushDeliveryVerificationResponse{
		OrderID: orderID, TicketStatus: PushStatus(ticketStatus), ReceiptStatus: PushStatus(receiptStatus),
		DeviceConfirmed: true, Delivered: nextDeliveredAt != nil,
		AppBuildID: storedBuildID, Platform: storedPlatform, DeviceIDSHA256: storedDeviceHash,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func savePushDeliveryIdempotency(
	ctx context.Context,
	tx pgx.Tx,
	request httpx.IdempotencyRequest,
	hasIdempotency bool,
	response PushDeliveryVerificationResponse,
) error {
	if !hasIdempotency {
		return nil
	}
	responseBody, err := httpx.MarshalEnvelope(response, httpx.RequestID(ctx))
	if err != nil {
		return err
	}
	return httpx.SaveIdempotencyRecord(ctx, tx, request.UserID, request.Route, request.Key, httpx.IdempotencyRecord{
		RequestHash:  request.RequestHash,
		ResponseCode: http.StatusOK,
		ResponseBody: responseBody,
	})
}

func (s *SQLPushDeliveryService) VerifyDelivery(ctx context.Context, deliveryID uuid.UUID, binding nativeattestation.Binding) (PushDelivery, error) {
	if !validAcceptanceBinding(binding) || s == nil || s.pool == nil {
		return PushDelivery{}, ErrPushDeliveryForbidden
	}
	var (
		record           PushDelivery
		storedOrderID    uuid.UUID
		storedBuildID    string
		storedPlatform   string
		storedDeviceHash string
		ticketStatus     string
		receiptStatus    string
		confirmedAt      *time.Time
		deliveredAt      *time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT r.user_id, o.public_id, r.native_build_id, r.native_platform,
		       rtrim(r.native_device_id_sha256), r.expo_ticket_id, r.expo_receipt_id,
		       r.ticket_status, r.receipt_status, r.device_confirmed_at,
		       r.delivered_at, r.created_at
		FROM push_delivery_receipts r
		JOIN orders o ON o.id = r.order_id
		WHERE r.public_id = $1 AND r.user_id = $2
	`, deliveryID, binding.UserID).Scan(
		&record.UserID, &storedOrderID, &storedBuildID, &storedPlatform,
		&storedDeviceHash, &record.ExpoTicketID, &record.ExpoReceiptID,
		&ticketStatus, &receiptStatus, &confirmedAt, &deliveredAt, &record.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PushDelivery{}, ErrPushDeliveryForbidden
	}
	if err != nil {
		return PushDelivery{}, err
	}
	record.ID = deliveryID
	record.OrderID = storedOrderID
	record.Binding = nativeattestation.Binding{
		UserID: record.UserID, BuildID: storedBuildID, Platform: storedPlatform,
		DeviceIDHash: storedDeviceHash, Physical: true,
	}
	record.ExpoTicketStatus = PushStatus(ticketStatus)
	record.ExpoReceiptStatus = PushStatus(receiptStatus)
	record.DeviceConfirmed = confirmedAt != nil
	record.Delivered = deliveredAt != nil
	record.DeliveredAt = deliveredAt
	if !sameAcceptanceBinding(record.Binding, binding) {
		return PushDelivery{}, ErrPushDeliveryForbidden
	}
	if !record.Delivered {
		return PushDelivery{}, ErrPushDeliveryInvalidState
	}
	return record, nil
}

func validSQLPushDeliveryInput(input PushDeliveryInput) bool {
	return input.UserID > 0 && input.UserID == input.Binding.UserID &&
		validAcceptanceBinding(input.Binding) && input.OrderID != uuid.Nil &&
		input.OrderID.Version() == 7 && input.DeviceTokenID != uuid.Nil &&
		input.ExpoTicketID != "" && validPushStatus(input.ExpoTicketStatus) &&
		validPushStatus(input.ExpoReceiptStatus) &&
		(input.ExpoReceiptStatus != PushStatusOK || input.ExpoReceiptID != "")
}
