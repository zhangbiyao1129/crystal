package notification

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
)

type acceptanceTestVerifier struct{}

func (acceptanceTestVerifier) Verify(_ context.Context, _ nativeattestation.Challenge, proof string) error {
	if proof == "" {
		return nativeattestation.ErrInvalidProof
	}
	return nil
}

func TestNativeAcceptanceChallengeLifecycle(t *testing.T) {
	now := time.Date(2026, 7, 18, 14, 0, 0, 0, time.UTC)
	service := NewNativeAcceptanceService(acceptanceTestVerifier{}, func() time.Time { return now })
	binding := nativeattestation.Binding{
		UserID:       41,
		BuildID:      "ios-preview-20260718",
		Platform:     "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}

	first, err := service.IssueChallenge(context.Background(), binding, AcceptancePurposeLoginProbe)
	if err != nil {
		t.Fatalf("first challenge: %v", err)
	}
	second, err := service.IssueChallenge(context.Background(), binding, AcceptancePurposeLoginProbe)
	if err != nil {
		t.Fatalf("reissued challenge: %v", err)
	}
	if _, err := service.Verify(context.Background(), first.ID, binding, AcceptancePurposeLoginProbe, "proof-value"); !errors.Is(err, ErrAcceptanceInvalidState) {
		t.Fatalf("closed challenge error = %v, want ErrAcceptanceInvalidState", err)
	}

	token, err := service.Verify(context.Background(), second.ID, binding, AcceptancePurposeLoginProbe, "proof-value")
	if err != nil {
		t.Fatalf("verify acceptance challenge: %v", err)
	}
	if token.Purpose != AcceptancePurposeLoginProbe || token.Value == "" {
		t.Fatalf("acceptance token = %+v, want login-probe token", token)
	}
	if err := service.Consume(context.Background(), token.Value, binding, AcceptancePurposeLoginProbe); err != nil {
		t.Fatalf("consume acceptance token: %v", err)
	}
	if err := service.Consume(context.Background(), token.Value, binding, AcceptancePurposeLoginProbe); !errors.Is(err, ErrAcceptanceConsumed) {
		t.Fatalf("replay acceptance token error = %v, want ErrAcceptanceConsumed", err)
	}

	if _, err := service.Verify(context.Background(), second.ID, binding, AcceptancePurposeLoginProbe, "proof-value"); !errors.Is(err, ErrAcceptanceInvalidState) {
		t.Fatalf("verified challenge replay error = %v, want ErrAcceptanceInvalidState", err)
	}
}
