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
	ErrInvalidLoginProbe      = errors.New("invalid native login probe")
	ErrInvalidFlowStep        = errors.New("invalid native flow step")
)

type LoginProvider string

const (
	LoginProviderApple  LoginProvider = "Apple"
	LoginProviderGoogle LoginProvider = "Google"
	LoginProviderEmail  LoginProvider = "Email"
)

const LoginProbePass = "PASS"

type LoginProbe struct {
	ID         uuid.UUID
	Binding    nativeattestation.Binding
	Provider   LoginProvider
	Result     string
	VerifiedAt time.Time
}

type FlowStep string

const (
	FlowStepPaymentSheetCompleted FlowStep = "payment_sheet_completed"
	FlowStepPaidOrderRefreshed    FlowStep = "paid_order_refreshed"
)

type FlowStepReceipt struct {
	ID         uuid.UUID
	Binding    nativeattestation.Binding
	OrderID    uuid.UUID
	Step       FlowStep
	VerifiedAt time.Time
}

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
	mu          sync.Mutex
	verifier    nativeattestation.Verifier
	now         func() time.Time
	challenges  map[uuid.UUID]*AcceptanceChallenge
	tokens      map[string]*AcceptanceToken
	loginProbes map[uuid.UUID]*LoginProbe
	flowSteps   map[uuid.UUID]*FlowStepReceipt
}

func NewNativeAcceptanceService(verifier nativeattestation.Verifier, now func() time.Time) *NativeAcceptanceService {
	if now == nil {
		now = time.Now
	}
	return &NativeAcceptanceService{
		verifier:    verifier,
		now:         now,
		challenges:  make(map[uuid.UUID]*AcceptanceChallenge),
		tokens:      make(map[string]*AcceptanceToken),
		loginProbes: make(map[uuid.UUID]*LoginProbe),
		flowSteps:   make(map[uuid.UUID]*FlowStepReceipt),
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

func (s *NativeAcceptanceService) RecordLoginProbe(ctx context.Context, token string, binding nativeattestation.Binding, provider LoginProvider) (LoginProbe, error) {
	if !validLoginProvider(provider) || !validAcceptanceBinding(binding) {
		return LoginProbe{}, ErrInvalidLoginProbe
	}
	if err := s.Consume(ctx, token, binding, AcceptancePurposeLoginProbe); err != nil {
		return LoginProbe{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return LoginProbe{}, err
	}
	probe := &LoginProbe{
		ID:         id,
		Binding:    binding,
		Provider:   provider,
		Result:     LoginProbePass,
		VerifiedAt: s.now(),
	}
	s.mu.Lock()
	s.loginProbes[id] = probe
	s.mu.Unlock()
	return *probe, nil
}

func (s *NativeAcceptanceService) VerifyLoginProbe(_ context.Context, id uuid.UUID, binding nativeattestation.Binding) (LoginProbe, error) {
	if !validAcceptanceBinding(binding) {
		return LoginProbe{}, ErrAcceptanceForbidden
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	probe, ok := s.loginProbes[id]
	if !ok || !sameAcceptanceBinding(probe.Binding, binding) {
		return LoginProbe{}, ErrAcceptanceForbidden
	}
	return *probe, nil
}

func (s *NativeAcceptanceService) RecordFlowStep(ctx context.Context, token string, binding nativeattestation.Binding, orderID uuid.UUID, step FlowStep) (FlowStepReceipt, error) {
	purpose, ok := purposeForFlowStep(step)
	if !ok || orderID == uuid.Nil || orderID.Version() != 7 || !validAcceptanceBinding(binding) {
		return FlowStepReceipt{}, ErrInvalidFlowStep
	}
	if err := s.Consume(ctx, token, binding, purpose); err != nil {
		return FlowStepReceipt{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return FlowStepReceipt{}, err
	}
	receipt := &FlowStepReceipt{
		ID:         id,
		Binding:    binding,
		OrderID:    orderID,
		Step:       step,
		VerifiedAt: s.now(),
	}
	s.mu.Lock()
	s.flowSteps[id] = receipt
	s.mu.Unlock()
	return *receipt, nil
}

func (s *NativeAcceptanceService) VerifyFlowStep(_ context.Context, id uuid.UUID, binding nativeattestation.Binding) (FlowStepReceipt, error) {
	if !validAcceptanceBinding(binding) {
		return FlowStepReceipt{}, ErrAcceptanceForbidden
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	receipt, ok := s.flowSteps[id]
	if !ok || !sameAcceptanceBinding(receipt.Binding, binding) {
		return FlowStepReceipt{}, ErrAcceptanceForbidden
	}
	return *receipt, nil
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

func validLoginProvider(provider LoginProvider) bool {
	switch provider {
	case LoginProviderApple, LoginProviderGoogle, LoginProviderEmail:
		return true
	default:
		return false
	}
}

func purposeForFlowStep(step FlowStep) (AcceptancePurpose, bool) {
	switch step {
	case FlowStepPaymentSheetCompleted:
		return AcceptancePurposePaymentSheetStep, true
	case FlowStepPaidOrderRefreshed:
		return AcceptancePurposeOrderRefreshStep, true
	default:
		return "", false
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
