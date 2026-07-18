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
