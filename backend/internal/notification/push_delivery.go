package notification

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
)

type PushStatus string

const (
	PushStatusPending PushStatus = "pending"
	PushStatusOK      PushStatus = "ok"
	PushStatusError   PushStatus = "error"
)

var (
	ErrPushDeliveryForbidden    = errors.New("push delivery binding forbidden")
	ErrPushDeliveryNotFound     = errors.New("push delivery not found")
	ErrPushDeliveryInvalidState = errors.New("push delivery is not verified")
)

type PushDeliveryInput struct {
	UserID            int64
	OrderID           uuid.UUID
	Binding           nativeattestation.Binding
	DeviceTokenID     uuid.UUID
	ExpoTicketID      string
	ExpoTicketStatus  PushStatus
	ExpoReceiptID     string
	ExpoReceiptStatus PushStatus
}

type PushDelivery struct {
	ID                uuid.UUID
	UserID            int64
	OrderID           uuid.UUID
	Binding           nativeattestation.Binding
	DeviceTokenID     uuid.UUID
	ExpoTicketID      string
	ExpoTicketStatus  PushStatus
	ExpoReceiptID     string
	ExpoReceiptStatus PushStatus
	DeviceConfirmed   bool
	Delivered         bool
	CreatedAt         time.Time
	DeliveredAt       *time.Time
}

type PushDeliveryService struct {
	mu         sync.Mutex
	acceptance *NativeAcceptanceService
	now        func() time.Time
	deliveries map[uuid.UUID]*PushDelivery
}

func NewPushDeliveryService(acceptance *NativeAcceptanceService, now func() time.Time) *PushDeliveryService {
	if now == nil {
		now = time.Now
	}
	return &PushDeliveryService{
		acceptance: acceptance,
		now:        now,
		deliveries: make(map[uuid.UUID]*PushDelivery),
	}
}

func (s *PushDeliveryService) RecordDelivery(_ context.Context, input PushDeliveryInput) (PushDelivery, error) {
	if s == nil || input.UserID <= 0 || input.UserID != input.Binding.UserID ||
		!validAcceptanceBinding(input.Binding) || input.OrderID == uuid.Nil ||
		input.OrderID.Version() != 7 || input.DeviceTokenID == uuid.Nil || input.ExpoTicketID == "" ||
		!validPushStatus(input.ExpoTicketStatus) || !validPushStatus(input.ExpoReceiptStatus) ||
		(input.ExpoReceiptStatus == PushStatusOK && input.ExpoReceiptID == "") {
		return PushDelivery{}, ErrPushDeliveryForbidden
	}
	id, err := uuid.NewV7()
	if err != nil {
		return PushDelivery{}, err
	}
	delivery := &PushDelivery{
		ID:                id,
		UserID:            input.UserID,
		OrderID:           input.OrderID,
		Binding:           input.Binding,
		DeviceTokenID:     input.DeviceTokenID,
		ExpoTicketID:      input.ExpoTicketID,
		ExpoTicketStatus:  input.ExpoTicketStatus,
		ExpoReceiptID:     input.ExpoReceiptID,
		ExpoReceiptStatus: input.ExpoReceiptStatus,
		CreatedAt:         s.now(),
	}
	s.mu.Lock()
	s.deliveries[id] = delivery
	s.mu.Unlock()
	return *delivery, nil
}

func (s *PushDeliveryService) ConfirmDevice(ctx context.Context, deliveryID, orderID uuid.UUID, binding nativeattestation.Binding, acceptanceToken string) error {
	if s == nil || !validAcceptanceBinding(binding) || orderID == uuid.Nil || orderID.Version() != 7 {
		return ErrPushDeliveryForbidden
	}
	s.mu.Lock()
	delivery, ok := s.deliveries[deliveryID]
	if !ok || delivery.UserID != binding.UserID ||
		delivery.OrderID != orderID || !sameAcceptanceBinding(delivery.Binding, binding) {
		s.mu.Unlock()
		return ErrPushDeliveryForbidden
	}
	if delivery.DeviceConfirmed {
		s.mu.Unlock()
		return nil
	}
	acceptance := s.acceptance
	s.mu.Unlock()
	if acceptance == nil {
		return ErrPushDeliveryForbidden
	}
	if err := acceptance.Consume(ctx, acceptanceToken, binding, AcceptancePurposePushDeliveryConfirm); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	delivery, ok = s.deliveries[deliveryID]
	if !ok || delivery.UserID != binding.UserID ||
		delivery.OrderID != orderID || !sameAcceptanceBinding(delivery.Binding, binding) {
		return ErrPushDeliveryForbidden
	}
	delivery.DeviceConfirmed = true
	if delivery.ExpoTicketStatus == PushStatusOK && delivery.ExpoReceiptStatus == PushStatusOK {
		now := s.now()
		delivery.Delivered = true
		delivery.DeliveredAt = &now
	}
	return nil
}

func (s *PushDeliveryService) VerifyDelivery(_ context.Context, deliveryID uuid.UUID, binding nativeattestation.Binding) (PushDelivery, error) {
	if s == nil || !validAcceptanceBinding(binding) {
		return PushDelivery{}, ErrPushDeliveryForbidden
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delivery, ok := s.deliveries[deliveryID]
	if !ok || delivery.UserID != binding.UserID || !sameAcceptanceBinding(delivery.Binding, binding) {
		return PushDelivery{}, ErrPushDeliveryForbidden
	}
	if !delivery.Delivered {
		return PushDelivery{}, ErrPushDeliveryInvalidState
	}
	return *delivery, nil
}

func validPushStatus(status PushStatus) bool {
	return status == PushStatusPending || status == PushStatusOK || status == PushStatusError
}
