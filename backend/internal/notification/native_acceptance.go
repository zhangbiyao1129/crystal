package notification

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
)

type AcceptancePurpose string

const (
	AcceptancePurposeLoginProbe          AcceptancePurpose = "login_probe"
	AcceptancePurposePaymentSheetStep    AcceptancePurpose = "payment_sheet_step"
	AcceptancePurposeOrderRefreshStep    AcceptancePurpose = "order_refresh_step"
	AcceptancePurposePushDeliveryConfirm AcceptancePurpose = "push_delivery_confirm"
)

var (
	ErrInvalidAcceptance      = errors.New("invalid native acceptance request")
	ErrAcceptanceForbidden    = errors.New("native acceptance binding forbidden")
	ErrAcceptanceExpired      = errors.New("native acceptance expired")
	ErrAcceptanceInvalidState = errors.New("native acceptance is not usable")
	ErrAcceptanceConsumed     = errors.New("native acceptance already consumed")
)

type AcceptanceChallenge struct {
	ID        uuid.UUID
	Secret    string
	Binding   nativeattestation.Binding
	Purpose   AcceptancePurpose
	ExpiresAt time.Time
	ClosedAt  *time.Time
}

type AcceptanceToken struct {
	Value      string
	Binding    nativeattestation.Binding
	Purpose    AcceptancePurpose
	ExpiresAt  time.Time
	ConsumedAt *time.Time
}

type NativeAcceptanceService struct {
	mu         sync.Mutex
	verifier   nativeattestation.Verifier
	now        func() time.Time
	challenges map[uuid.UUID]*AcceptanceChallenge
	tokens     map[string]*AcceptanceToken
}

func NewNativeAcceptanceService(verifier nativeattestation.Verifier, now func() time.Time) *NativeAcceptanceService {
	if now == nil {
		now = time.Now
	}
	return &NativeAcceptanceService{
		verifier:   verifier,
		now:        now,
		challenges: make(map[uuid.UUID]*AcceptanceChallenge),
		tokens:     make(map[string]*AcceptanceToken),
	}
}

func (s *NativeAcceptanceService) IssueChallenge(_ context.Context, binding nativeattestation.Binding, purpose AcceptancePurpose) (AcceptanceChallenge, error) {
	if !validAcceptanceBinding(binding) || !validAcceptancePurpose(purpose) {
		return AcceptanceChallenge{}, ErrInvalidAcceptance
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	for _, challenge := range s.challenges {
		if challenge.ClosedAt == nil && challenge.Purpose == purpose && sameAcceptanceBinding(challenge.Binding, binding) {
			closedAt := now
			challenge.ClosedAt = &closedAt
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return AcceptanceChallenge{}, err
	}
	challenge := &AcceptanceChallenge{
		ID:        id,
		Secret:    id.String(),
		Binding:   binding,
		Purpose:   purpose,
		ExpiresAt: now.Add(5 * time.Minute),
	}
	s.challenges[id] = challenge
	return *challenge, nil
}

func (s *NativeAcceptanceService) Verify(ctx context.Context, challengeID uuid.UUID, binding nativeattestation.Binding, purpose AcceptancePurpose, proof string) (AcceptanceToken, error) {
	if !validAcceptanceBinding(binding) || !validAcceptancePurpose(purpose) {
		return AcceptanceToken{}, ErrInvalidAcceptance
	}
	s.mu.Lock()
	challenge, ok := s.challenges[challengeID]
	if !ok || !sameAcceptanceBinding(challenge.Binding, binding) || challenge.Purpose != purpose {
		s.mu.Unlock()
		return AcceptanceToken{}, ErrAcceptanceForbidden
	}
	now := s.now()
	if !now.Before(challenge.ExpiresAt) {
		s.mu.Unlock()
		return AcceptanceToken{}, ErrAcceptanceExpired
	}
	if challenge.ClosedAt != nil {
		s.mu.Unlock()
		return AcceptanceToken{}, ErrAcceptanceInvalidState
	}
	verifier := s.verifier
	providerChallenge := nativeattestation.Challenge{
		ID:        challenge.ID,
		Secret:    challenge.Secret,
		Binding:   challenge.Binding,
		ExpiresAt: challenge.ExpiresAt,
		ClosedAt:  challenge.ClosedAt,
	}
	s.mu.Unlock()

	if verifier == nil {
		return AcceptanceToken{}, ErrInvalidAcceptance
	}
	if err := verifier.Verify(ctx, providerChallenge, proof); err != nil {
		return AcceptanceToken{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	challenge, ok = s.challenges[challengeID]
	if !ok || !sameAcceptanceBinding(challenge.Binding, binding) || challenge.Purpose != purpose {
		return AcceptanceToken{}, ErrAcceptanceForbidden
	}
	if challenge.ClosedAt != nil {
		return AcceptanceToken{}, ErrAcceptanceInvalidState
	}
	closedAt := s.now()
	challenge.ClosedAt = &closedAt
	tokenID, err := uuid.NewV7()
	if err != nil {
		return AcceptanceToken{}, err
	}
	token := &AcceptanceToken{
		Value:     tokenID.String(),
		Binding:   binding,
		Purpose:   purpose,
		ExpiresAt: s.now().Add(30 * time.Minute),
	}
	s.tokens[token.Value] = token
	return *token, nil
}

func (s *NativeAcceptanceService) Consume(_ context.Context, value string, binding nativeattestation.Binding, purpose AcceptancePurpose) error {
	if !validAcceptanceBinding(binding) || !validAcceptancePurpose(purpose) {
		return ErrAcceptanceForbidden
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	token, ok := s.tokens[value]
	if !ok || token.Purpose != purpose || !sameAcceptanceBinding(token.Binding, binding) {
		return ErrAcceptanceForbidden
	}
	now := s.now()
	if !now.Before(token.ExpiresAt) {
		return ErrAcceptanceExpired
	}
	if token.ConsumedAt != nil {
		return ErrAcceptanceConsumed
	}
	token.ConsumedAt = &now
	return nil
}

func validAcceptancePurpose(purpose AcceptancePurpose) bool {
	switch purpose {
	case AcceptancePurposeLoginProbe, AcceptancePurposePaymentSheetStep,
		AcceptancePurposeOrderRefreshStep, AcceptancePurposePushDeliveryConfirm:
		return true
	default:
		return false
	}
}

func validAcceptanceBinding(binding nativeattestation.Binding) bool {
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

func sameAcceptanceBinding(left, right nativeattestation.Binding) bool {
	return left.UserID == right.UserID &&
		left.BuildID == right.BuildID &&
		left.Platform == right.Platform &&
		left.DeviceIDHash == right.DeviceIDHash &&
		left.Physical == right.Physical
}
