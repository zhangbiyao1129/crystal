package integration

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
	"github.com/zhangxiuzi/crystal/backend/internal/notification"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

type m5AcceptanceVerifier struct{}

func (m5AcceptanceVerifier) Verify(_ context.Context, _ nativeattestation.Challenge, proof string) error {
	if proof == "" {
		return nativeattestation.ErrInvalidProof
	}
	return nil
}

func TestM5SQLNativeAcceptanceLifecycle(t *testing.T) {
	env := newM4TestEnv(t)
	applyM5NativeAcceptanceMigration(t, env)
	ctx := context.Background()
	now := time.Date(2026, 7, 18, 14, 30, 0, 0, time.UTC)
	service := notification.NewSQLNativeAcceptanceService(env.pool, m5AcceptanceVerifier{}, func() time.Time { return now })
	userID := insertM5UploadUser(t, env, "m5-native-acceptance")
	binding := nativeattestation.Binding{
		UserID:       userID,
		BuildID:      "ios-preview-20260718",
		Platform:     "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}

	first, err := service.IssueChallenge(ctx, binding, notification.AcceptancePurposeLoginProbe)
	if err != nil {
		t.Fatalf("first SQL acceptance challenge: %v", err)
	}
	second, err := service.IssueChallenge(ctx, binding, notification.AcceptancePurposeLoginProbe)
	if err != nil {
		t.Fatalf("reissued SQL acceptance challenge: %v", err)
	}
	if _, err := service.Verify(ctx, first.ID, binding, notification.AcceptancePurposeLoginProbe, "proof-value"); !errors.Is(err, notification.ErrAcceptanceInvalidState) {
		t.Fatalf("closed SQL challenge error = %v, want ErrAcceptanceInvalidState", err)
	}
	token, err := service.Verify(ctx, second.ID, binding, notification.AcceptancePurposeLoginProbe, "proof-value")
	if err != nil {
		t.Fatalf("verify SQL acceptance challenge: %v", err)
	}
	if err := service.Consume(ctx, token.Value, binding, notification.AcceptancePurposeLoginProbe); err != nil {
		t.Fatalf("consume SQL acceptance token: %v", err)
	}
	if err := service.Consume(ctx, token.Value, binding, notification.AcceptancePurposeLoginProbe); !errors.Is(err, notification.ErrAcceptanceConsumed) {
		t.Fatalf("replay SQL acceptance token error = %v, want ErrAcceptanceConsumed", err)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM native_acceptance_attestations WHERE verified_at IS NOT NULL AND consumed_at IS NOT NULL"); got != 1 {
		t.Fatalf("verified and consumed acceptance rows = %d, want 1", got)
	}
}

func TestM5SQLNativeAcceptanceIdempotencyReplaysIssueAndVerify(t *testing.T) {
	env := newM4TestEnv(t)
	applyM5NativeAcceptanceMigration(t, env)
	ctx := context.Background()
	now := time.Date(2026, 7, 18, 14, 45, 0, 0, time.UTC)
	service := notification.NewSQLNativeAcceptanceService(env.pool, m5AcceptanceVerifier{}, func() time.Time { return now })
	userID := insertM5UploadUser(t, env, "m5-native-idempotency")
	binding := nativeattestation.Binding{
		UserID:       userID,
		BuildID:      "ios-preview-20260718",
		Platform:     "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}
	issueRequest := httpx.IdempotencyRequest{
		UserID:      userID,
		Route:       "POST /native/acceptance-attestations/challenge",
		Key:         "m5-native-issue-0001",
		RequestHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	issueCtx := httpx.WithIdempotencyRequest(ctx, issueRequest)
	firstChallenge, err := service.IssueChallenge(issueCtx, binding, notification.AcceptancePurposeLoginProbe)
	if err != nil {
		t.Fatalf("first issue acceptance challenge: %v", err)
	}
	secondChallenge, err := service.IssueChallenge(issueCtx, binding, notification.AcceptancePurposeLoginProbe)
	if err != nil {
		t.Fatalf("replayed issue acceptance challenge: %v", err)
	}
	if secondChallenge.ID != firstChallenge.ID || secondChallenge.Secret != firstChallenge.Secret {
		t.Fatalf("replayed challenge = %+v, want %+v", secondChallenge, firstChallenge)
	}

	verifyRequest := httpx.IdempotencyRequest{
		UserID:      userID,
		Route:       "POST /native/acceptance-attestations/verify",
		Key:         "m5-native-verify-0001",
		RequestHash: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	}
	verifyCtx := httpx.WithIdempotencyRequest(ctx, verifyRequest)
	firstToken, err := service.Verify(verifyCtx, firstChallenge.ID, binding, notification.AcceptancePurposeLoginProbe, "proof-value")
	if err != nil {
		t.Fatalf("first verify acceptance challenge: %v", err)
	}
	secondToken, err := service.Verify(verifyCtx, firstChallenge.ID, binding, notification.AcceptancePurposeLoginProbe, "proof-value")
	if err != nil {
		t.Fatalf("replayed verify acceptance challenge: %v", err)
	}
	if secondToken.Value != firstToken.Value || !secondToken.ExpiresAt.Equal(firstToken.ExpiresAt) {
		t.Fatalf("replayed token = %+v, want %+v", secondToken, firstToken)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*) FROM idempotency_records
		WHERE user_id = $1 AND route IN (
			'POST /native/acceptance-attestations/challenge',
			'POST /native/acceptance-attestations/verify'
		)
	`, userID); got != 2 {
		t.Fatalf("native acceptance idempotency records = %d, want 2", got)
	}
}

func TestM5SQLNativeLoginAndFlowReceipts(t *testing.T) {
	env := newM4TestEnv(t)
	applyM5NativeAcceptanceMigration(t, env)
	ctx := context.Background()
	now := time.Date(2026, 7, 18, 15, 0, 0, 0, time.UTC)
	service := notification.NewSQLNativeAcceptanceService(env.pool, m5AcceptanceVerifier{}, func() time.Time { return now })
	fixture := seedM4Fixture(t, env.pool, 1)
	_, orderID := insertM4Order(t, env.pool, fixture, "pending_payment", 100)
	binding := nativeattestation.Binding{
		UserID:       fixture.userID,
		BuildID:      "ios-preview-20260718",
		Platform:     "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}

	loginChallenge, err := service.IssueChallenge(ctx, binding, notification.AcceptancePurposeLoginProbe)
	if err != nil {
		t.Fatalf("SQL login challenge: %v", err)
	}
	loginToken, err := service.Verify(ctx, loginChallenge.ID, binding, notification.AcceptancePurposeLoginProbe, "login-proof")
	if err != nil {
		t.Fatalf("SQL login verification: %v", err)
	}
	probe, err := service.RecordLoginProbe(ctx, loginToken.Value, binding, notification.LoginProviderApple)
	if err != nil {
		t.Fatalf("SQL login probe: %v", err)
	}
	if _, err := service.VerifyLoginProbe(ctx, probe.ID, binding); err != nil {
		t.Fatalf("SQL login probe verification: %v", err)
	}

	flowChallenge, err := service.IssueChallenge(ctx, binding, notification.AcceptancePurposePaymentSheetStep)
	if err != nil {
		t.Fatalf("SQL flow challenge: %v", err)
	}
	flowToken, err := service.Verify(ctx, flowChallenge.ID, binding, notification.AcceptancePurposePaymentSheetStep, "flow-proof")
	if err != nil {
		t.Fatalf("SQL flow verification: %v", err)
	}
	receipt, err := service.RecordFlowStep(ctx, flowToken.Value, binding, orderID, notification.FlowStepPaymentSheetCompleted)
	if err != nil {
		t.Fatalf("SQL flow receipt: %v", err)
	}
	if _, err := service.VerifyFlowStep(ctx, receipt.ID, binding); err != nil {
		t.Fatalf("SQL flow receipt verification: %v", err)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM native_login_probes WHERE result = 'PASS'"); got != 1 {
		t.Fatalf("native login probe rows = %d, want 1", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM native_flow_step_receipts WHERE step = 'payment_sheet_completed'"); got != 1 {
		t.Fatalf("native flow receipt rows = %d, want 1", got)
	}
}

func TestM5SQLNativeReceiptIdempotencyReplaysLoginAndFlow(t *testing.T) {
	env := newM4TestEnv(t)
	applyM5NativeAcceptanceMigration(t, env)
	ctx := context.Background()
	now := time.Date(2026, 7, 18, 15, 15, 0, 0, time.UTC)
	service := notification.NewSQLNativeAcceptanceService(env.pool, m5AcceptanceVerifier{}, func() time.Time { return now })
	fixture := seedM4Fixture(t, env.pool, 1)
	_, orderID := insertM4Order(t, env.pool, fixture, "pending_payment", 100)
	binding := nativeattestation.Binding{
		UserID:       fixture.userID,
		BuildID:      "ios-preview-20260718",
		Platform:     "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}

	loginChallenge, err := service.IssueChallenge(ctx, binding, notification.AcceptancePurposeLoginProbe)
	if err != nil {
		t.Fatalf("login challenge: %v", err)
	}
	loginToken, err := service.Verify(ctx, loginChallenge.ID, binding, notification.AcceptancePurposeLoginProbe, "login-proof")
	if err != nil {
		t.Fatalf("login token: %v", err)
	}
	loginRequest := httpx.IdempotencyRequest{
		UserID:      fixture.userID,
		Route:       "POST /native/login-probes",
		Key:         "m5-native-login-0001",
		RequestHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	loginCtx := httpx.WithIdempotencyRequest(ctx, loginRequest)
	firstProbe, err := service.RecordLoginProbe(loginCtx, loginToken.Value, binding, notification.LoginProviderApple)
	if err != nil {
		t.Fatalf("first login probe: %v", err)
	}
	secondProbe, err := service.RecordLoginProbe(loginCtx, loginToken.Value, binding, notification.LoginProviderApple)
	if err != nil {
		t.Fatalf("replayed login probe: %v", err)
	}
	if secondProbe.ID != firstProbe.ID || secondProbe.Result != firstProbe.Result {
		t.Fatalf("replayed login probe = %+v, want %+v", secondProbe, firstProbe)
	}

	flowChallenge, err := service.IssueChallenge(ctx, binding, notification.AcceptancePurposePaymentSheetStep)
	if err != nil {
		t.Fatalf("flow challenge: %v", err)
	}
	flowToken, err := service.Verify(ctx, flowChallenge.ID, binding, notification.AcceptancePurposePaymentSheetStep, "flow-proof")
	if err != nil {
		t.Fatalf("flow token: %v", err)
	}
	flowRequest := httpx.IdempotencyRequest{
		UserID:      fixture.userID,
		Route:       "POST /native/flow-steps",
		Key:         "m5-native-flow-0001",
		RequestHash: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	}
	flowCtx := httpx.WithIdempotencyRequest(ctx, flowRequest)
	firstReceipt, err := service.RecordFlowStep(flowCtx, flowToken.Value, binding, orderID, notification.FlowStepPaymentSheetCompleted)
	if err != nil {
		t.Fatalf("first flow receipt: %v", err)
	}
	secondReceipt, err := service.RecordFlowStep(flowCtx, flowToken.Value, binding, orderID, notification.FlowStepPaymentSheetCompleted)
	if err != nil {
		t.Fatalf("replayed flow receipt: %v", err)
	}
	if secondReceipt.ID != firstReceipt.ID || secondReceipt.OrderID != firstReceipt.OrderID {
		t.Fatalf("replayed flow receipt = %+v, want %+v", secondReceipt, firstReceipt)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*) FROM native_login_probes WHERE user_id = $1 AND result = 'PASS'
	`, fixture.userID); got != 1 {
		t.Fatalf("native login probe rows = %d, want 1", got)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*) FROM native_flow_step_receipts WHERE user_id = $1 AND step = 'payment_sheet_completed'
	`, fixture.userID); got != 1 {
		t.Fatalf("native flow receipt rows = %d, want 1", got)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*) FROM idempotency_records
		WHERE user_id = $1 AND route IN ('POST /native/login-probes', 'POST /native/flow-steps')
	`, fixture.userID); got != 2 {
		t.Fatalf("native receipt idempotency records = %d, want 2", got)
	}
}

func applyM5NativeAcceptanceMigration(t *testing.T, env *m4TestEnv) {
	t.Helper()
	migration, err := os.ReadFile(filepath.Join(repoRootFromTest(), "backend", "db", "migrations", "000005_native_acceptance.sql"))
	if err != nil {
		t.Fatalf("read M5 native acceptance migration: %v", err)
	}
	if output, err := schemaRunInput(migration, "docker", "exec", "-i", env.container,
		"psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura"); err != nil {
		t.Fatalf("apply M5 native acceptance migration: %v: %s", err, output)
	}
}
