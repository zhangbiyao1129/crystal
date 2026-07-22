package notification

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidPushToken   = errors.New("invalid push token registration")
	ErrPushTokenForbidden = errors.New("push token ownership forbidden")
	ErrPushTokenNotFound  = errors.New("push token registration not found")
)

type DeviceBinding struct {
	UserID       int64
	BuildID      string
	Platform     string
	DeviceIDHash string
	Physical     bool
}

type PushTokenInput struct {
	Token    string
	Platform string
}

type DeviceToken struct {
	ID           uuid.UUID
	UserID       int64
	Token        string
	Platform     string
	BuildID      string
	DeviceIDHash string
	Enabled      bool
	LastSeenAt   time.Time
}

type DeviceTokenService struct {
	mu       sync.Mutex
	now      func() time.Time
	byToken  map[string]*DeviceToken
	byDevice map[string]*DeviceToken
}

func NewDeviceTokenService(now func() time.Time) *DeviceTokenService {
	if now == nil {
		now = time.Now
	}
	return &DeviceTokenService{
		now:      now,
		byToken:  make(map[string]*DeviceToken),
		byDevice: make(map[string]*DeviceToken),
	}
}

func (s *DeviceTokenService) Register(_ context.Context, binding DeviceBinding, input PushTokenInput) (DeviceToken, error) {
	if !validDeviceBinding(binding) || input.Token == "" || len(input.Token) > 1024 || input.Platform != binding.Platform {
		return DeviceToken{}, ErrInvalidPushToken
	}
	if s == nil {
		return DeviceToken{}, ErrInvalidPushToken
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	if existing, ok := s.byToken[input.Token]; ok {
		if !sameDevice(existing, binding) {
			return DeviceToken{}, ErrPushTokenForbidden
		}
		existing.Enabled = true
		existing.LastSeenAt = now
		return *existing, nil
	}

	key := deviceKey(binding)
	if existing, ok := s.byDevice[key]; ok {
		delete(s.byToken, existing.Token)
		existing.Token = input.Token
		existing.Enabled = true
		existing.LastSeenAt = now
		s.byToken[input.Token] = existing
		return *existing, nil
	}

	id, err := uuid.NewV7()
	if err != nil {
		return DeviceToken{}, err
	}
	record := &DeviceToken{
		ID:           id,
		UserID:       binding.UserID,
		Token:        input.Token,
		Platform:     binding.Platform,
		BuildID:      binding.BuildID,
		DeviceIDHash: binding.DeviceIDHash,
		Enabled:      true,
		LastSeenAt:   now,
	}
	s.byToken[record.Token] = record
	s.byDevice[key] = record
	return *record, nil
}

func (s *DeviceTokenService) Verify(_ context.Context, binding DeviceBinding) (DeviceToken, error) {
	if !validDeviceBinding(binding) {
		return DeviceToken{}, ErrPushTokenForbidden
	}
	if s == nil {
		return DeviceToken{}, ErrPushTokenNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.byDevice[deviceKey(binding)]
	if !ok || record.UserID != binding.UserID || !record.Enabled {
		return DeviceToken{}, ErrPushTokenNotFound
	}
	record.LastSeenAt = s.now()
	return *record, nil
}

func validDeviceBinding(binding DeviceBinding) bool {
	if binding.UserID <= 0 || binding.BuildID == "" || !binding.Physical {
		return false
	}
	if binding.Platform != "ios" && binding.Platform != "android" {
		return false
	}
	if len(binding.DeviceIDHash) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(binding.DeviceIDHash)
	return err == nil
}

func sameDevice(record *DeviceToken, binding DeviceBinding) bool {
	return record.UserID == binding.UserID &&
		record.BuildID == binding.BuildID &&
		record.Platform == binding.Platform &&
		record.DeviceIDHash == binding.DeviceIDHash
}

func deviceKey(binding DeviceBinding) string {
	return fmt.Sprintf("%d:%s:%s:%s", binding.UserID, binding.Platform, binding.BuildID, binding.DeviceIDHash)
}
