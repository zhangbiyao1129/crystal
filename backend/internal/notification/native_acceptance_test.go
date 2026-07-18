package notification

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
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

func TestNativeLoginProbeVerification(t *testing.T) {
	now := time.Date(2026, 7, 18, 15, 0, 0, 0, time.UTC)
	service := NewNativeAcceptanceService(acceptanceTestVerifier{}, func() time.Time { return now })
	binding := acceptanceTestBinding()
	challenge, err := service.IssueChallenge(context.Background(), binding, AcceptancePurposeLoginProbe)
	if err != nil {
		t.Fatalf("login challenge: %v", err)
	}
	token, err := service.Verify(context.Background(), challenge.ID, binding, AcceptancePurposeLoginProbe, "proof-value")
	if err != nil {
		t.Fatalf("login challenge verification: %v", err)
	}
	probe, err := service.RecordLoginProbe(context.Background(), token.Value, binding, LoginProviderApple)
	if err != nil {
		t.Fatalf("record login probe: %v", err)
	}
	if probe.Provider != LoginProviderApple || probe.Result != LoginProbePass {
		t.Fatalf("login probe = %+v, want Apple/PASS", probe)
	}
	verified, err := service.VerifyLoginProbe(context.Background(), probe.ID, binding)
	if err != nil {
		t.Fatalf("verify login probe: %v", err)
	}
	if verified.ID != probe.ID || verified.Result != LoginProbePass {
		t.Fatalf("verified login probe = %+v", verified)
	}
	foreign := binding
	foreign.UserID++
	if _, err := service.VerifyLoginProbe(context.Background(), probe.ID, foreign); !errors.Is(err, ErrAcceptanceForbidden) {
		t.Fatalf("foreign login probe error = %v, want ErrAcceptanceForbidden", err)
	}
}

func TestNativeFlowStepVerification(t *testing.T) {
	now := time.Date(2026, 7, 18, 15, 30, 0, 0, time.UTC)
	service := NewNativeAcceptanceService(acceptanceTestVerifier{}, func() time.Time { return now })
	binding := acceptanceTestBinding()
	orderID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	challenge, err := service.IssueChallenge(context.Background(), binding, AcceptancePurposePaymentSheetStep)
	if err != nil {
		t.Fatalf("flow challenge: %v", err)
	}
	token, err := service.Verify(context.Background(), challenge.ID, binding, AcceptancePurposePaymentSheetStep, "proof-value")
	if err != nil {
		t.Fatalf("flow challenge verification: %v", err)
	}
	receipt, err := service.RecordFlowStep(context.Background(), token.Value, binding, orderID, FlowStepPaymentSheetCompleted)
	if err != nil {
		t.Fatalf("record flow step: %v", err)
	}
	if receipt.OrderID != orderID || receipt.Step != FlowStepPaymentSheetCompleted {
		t.Fatalf("flow receipt = %+v", receipt)
	}
	verified, err := service.VerifyFlowStep(context.Background(), receipt.ID, binding)
	if err != nil {
		t.Fatalf("verify flow step: %v", err)
	}
	if verified.ID != receipt.ID || verified.OrderID != orderID {
		t.Fatalf("verified flow receipt = %+v", verified)
	}
	if _, err := service.RecordFlowStep(context.Background(), token.Value, binding, orderID, FlowStepPaymentSheetCompleted); !errors.Is(err, ErrAcceptanceConsumed) {
		t.Fatalf("reused flow token error = %v, want ErrAcceptanceConsumed", err)
	}
}

func acceptanceTestBinding() nativeattestation.Binding {
	return nativeattestation.Binding{
		UserID:       41,
		BuildID:      "ios-preview-20260718",
		Platform:     "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}
}
