package nativeattestation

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
	ErrInvalidProof    = errors.New("invalid attestation proof")
	ErrForbidden       = errors.New("attestation binding forbidden")
	ErrExpired         = errors.New("attestation expired")
	ErrAlreadyConsumed = errors.New("attestation already consumed")
	ErrInvalidState    = errors.New("invalid attestation state")
)

type Binding struct {
	UserID       int64
	BuildID      string
	Platform     string
	DeviceIDHash string
	Physical     bool
}

type Challenge struct {
	ID        uuid.UUID
	Secret    string
	Binding   Binding
	ExpiresAt time.Time
	ClosedAt  *time.Time
}

type Token struct {
	Value      string
	Binding    Binding
	ExpiresAt  time.Time
	ConsumedAt *time.Time
}

type Verifier interface {
	Verify(context.Context, Challenge, string) error
}

type Service struct {
	mu         sync.Mutex
	verifier   Verifier
	now        func() time.Time
	challenges map[uuid.UUID]*Challenge
	tokens     map[string]*Token
}

func NewService(verifier Verifier, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{
		verifier:   verifier,
		now:        now,
		challenges: make(map[uuid.UUID]*Challenge),
		tokens:     make(map[string]*Token),
	}
}

func (s *Service) IssueChallenge(_ context.Context, binding Binding) (Challenge, error) {
	if err := validateBinding(binding); err != nil {
		return Challenge{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	for _, challenge := range s.challenges {
		if challenge.ClosedAt == nil && sameBinding(challenge.Binding, binding) {
			closedAt := now
			challenge.ClosedAt = &closedAt
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Challenge{}, err
	}
	challenge := &Challenge{
		ID:        id,
		Secret:    id.String(),
		Binding:   binding,
		ExpiresAt: now.Add(5 * time.Minute),
	}
	s.challenges[id] = challenge
	return *challenge, nil
}

func (s *Service) Verify(ctx context.Context, challengeID uuid.UUID, binding Binding, proof string) (Token, error) {
	if err := validateBinding(binding); err != nil {
		return Token{}, err
	}
	s.mu.Lock()
	challenge, ok := s.challenges[challengeID]
	if !ok {
		s.mu.Unlock()
		return Token{}, ErrForbidden
	}
	if !sameBinding(challenge.Binding, binding) {
		s.mu.Unlock()
		return Token{}, ErrForbidden
	}
	now := s.now()
	if !now.Before(challenge.ExpiresAt) {
		s.mu.Unlock()
		return Token{}, ErrExpired
	}
	if challenge.ClosedAt != nil {
		s.mu.Unlock()
		return Token{}, ErrInvalidState
	}
	verifier := s.verifier
	copyOfChallenge := *challenge
	s.mu.Unlock()

	if verifier == nil {
		return Token{}, fmt.Errorf("%w: verifier is required", ErrInvalidProof)
	}
	if err := verifier.Verify(ctx, copyOfChallenge, proof); err != nil {
		return Token{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	challenge, ok = s.challenges[challengeID]
	if !ok || !sameBinding(challenge.Binding, binding) {
		return Token{}, ErrForbidden
	}
	if challenge.ClosedAt != nil {
		return Token{}, ErrInvalidState
	}
	closedAt := s.now()
	challenge.ClosedAt = &closedAt
	tokenValue, err := uuid.NewV7()
	if err != nil {
		return Token{}, err
	}
	token := &Token{
		Value:     tokenValue.String(),
		Binding:   binding,
		ExpiresAt: s.now().Add(30 * time.Minute),
	}
	s.tokens[token.Value] = token
	return *token, nil
}

func (s *Service) Consume(_ context.Context, value string, binding Binding) error {
	if err := validateBinding(binding); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	token, ok := s.tokens[value]
	if !ok || !sameBinding(token.Binding, binding) {
		return ErrForbidden
	}
	now := s.now()
	if !now.Before(token.ExpiresAt) {
		return ErrExpired
	}
	if token.ConsumedAt != nil {
		return ErrAlreadyConsumed
	}
	token.ConsumedAt = &now
	return nil
}

func (s *Service) OpenChallengeCount(binding Binding) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	now := s.now()
	for _, challenge := range s.challenges {
		if challenge.ClosedAt == nil && now.Before(challenge.ExpiresAt) && sameBinding(challenge.Binding, binding) {
			count++
		}
	}
	return count
}

func HashToken(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func validateBinding(binding Binding) error {
	if binding.UserID <= 0 || binding.BuildID == "" || binding.DeviceIDHash == "" || !binding.Physical {
		return ErrForbidden
	}
	if binding.Platform != "ios" && binding.Platform != "android" {
		return ErrForbidden
	}
	return nil
}

func sameBinding(left, right Binding) bool {
	return left.UserID == right.UserID &&
		left.BuildID == right.BuildID &&
		left.Platform == right.Platform &&
		left.DeviceIDHash == right.DeviceIDHash &&
		left.Physical == right.Physical
}
