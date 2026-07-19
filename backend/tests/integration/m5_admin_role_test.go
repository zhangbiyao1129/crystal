package integration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/admin"
)

func TestM5SQLAdminRoleChangeWritesAuditAndOutbox(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	targetPublicID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abf")
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO users (public_id, clerk_user_id, email)
		VALUES ($1, 'm5-role-target', 'target@example.com')
	`, targetPublicID); err != nil {
		t.Fatalf("seed target user: %v", err)
	}

	result, err := admin.NewSQLService(env.pool).ChangeRole(
		context.Background(),
		admin.Actor{UserID: fixture.userID, Role: "admin"},
		targetPublicID,
		"operator",
		"fulfillment access",
	)
	if err != nil {
		t.Fatalf("change target role: %v", err)
	}
	if result.ID != targetPublicID || result.Role != "operator" || result.Email == nil || *result.Email != "target@example.com" {
		t.Fatalf("role result = %+v, want target operator", result)
	}
	if got := queryM4String(t, env.pool, "SELECT role::text FROM users WHERE public_id = $1", targetPublicID); got != "operator" {
		t.Fatalf("target role = %q, want operator", got)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*)
		FROM audit_logs
		WHERE action = 'user.role_changed'
		  AND target_public_id = $1
		  AND actor_user_id = $2
		  AND before = '{"role":"customer"}'::jsonb
		  AND after = '{"reason":"fulfillment access","role":"operator"}'::jsonb
	`, targetPublicID, fixture.userID); got != 1 {
		t.Fatalf("matching role audit logs = %d, want 1", got)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*)
		FROM outbox_jobs
		WHERE topic = 'user.role_changed'
		  AND payload->>'user_id' = $1
		  AND payload->>'role' = 'operator'
	`, targetPublicID.String()); got != 1 {
		t.Fatalf("matching role outbox jobs = %d, want 1", got)
	}
}

func TestM5SQLAdminRoleChangeRejectsNonAdminAndInvalidRole(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	targetPublicID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abf")
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO users (public_id, clerk_user_id)
		VALUES ($1, 'm5-role-target')
	`, targetPublicID); err != nil {
		t.Fatalf("seed target user: %v", err)
	}
	service := admin.NewSQLService(env.pool)

	if _, err := service.ChangeRole(
		context.Background(),
		admin.Actor{UserID: fixture.userID, Role: "operator"},
		targetPublicID,
		"admin",
		"elevate",
	); !errors.Is(err, admin.ErrAdminRoleRequired) {
		t.Fatalf("non-admin error = %v, want ErrAdminRoleRequired", err)
	}
	if _, err := service.ChangeRole(
		context.Background(),
		admin.Actor{UserID: fixture.userID, Role: "admin"},
		targetPublicID,
		"root",
		"invalid role",
	); !errors.Is(err, admin.ErrInvalidRole) {
		t.Fatalf("invalid role error = %v, want ErrInvalidRole", err)
	}
	if got := queryM4String(t, env.pool, "SELECT role::text FROM users WHERE public_id = $1", targetPublicID); got != "customer" {
		t.Fatalf("target role = %q, want customer", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM audit_logs WHERE target_public_id = $1", targetPublicID); got != 0 {
		t.Fatalf("audit rows = %d, want 0", got)
	}
}

func TestM5SQLAuditLogReadRedactsSnapshotsAndRequiresAdmin(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	targetPublicID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abf")
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO users (public_id, clerk_user_id)
		VALUES ($1, 'm5-audit-target')
	`, targetPublicID); err != nil {
		t.Fatalf("seed target user: %v", err)
	}
	service := admin.NewSQLService(env.pool)
	if _, err := service.ChangeRole(
		context.Background(),
		admin.Actor{UserID: fixture.userID, Role: "admin"},
		targetPublicID,
		"operator",
		"fulfillment access",
	); err != nil {
		t.Fatalf("create audit row: %v", err)
	}

	logs, err := service.ListAuditLogs(
		context.Background(),
		admin.Actor{UserID: fixture.userID, Role: "admin"},
		nil,
		50,
	)
	if err != nil {
		t.Fatalf("list audit logs: %v", err)
	}
	if len(logs.Items) != 1 || logs.Items[0].Action != "user.role_changed" {
		t.Fatalf("audit logs = %+v, want one role change", logs)
	}
	body, err := json.Marshal(logs)
	if err != nil {
		t.Fatalf("marshal audit response: %v", err)
	}
	if string(body) == "" || containsAny(string(body), "before", "after", "fulfillment access") {
		t.Fatalf("audit response exposes snapshot data: %s", body)
	}
	if _, err := service.ListAuditLogs(
		context.Background(),
		admin.Actor{UserID: fixture.userID, Role: "operator"},
		nil,
		50,
	); !errors.Is(err, admin.ErrAdminRoleRequired) {
		t.Fatalf("non-admin audit read error = %v, want ErrAdminRoleRequired", err)
	}
}

func TestAuditLogRedactsSensitiveFields(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	sensitiveKeys := []string{
		"recipient_name",
		"line1",
		"line2",
		"city",
		"postal_code",
		"phone",
		"email",
		"token",
		"client_secret",
		"upload_url",
		"presigned_url",
	}

	for _, key := range sensitiveKeys {
		t.Run(key, func(t *testing.T) {
			publicID, err := uuid.NewV7()
			if err != nil {
				t.Fatalf("create audit public ID: %v", err)
			}
			if _, err := env.pool.Exec(context.Background(), `
				INSERT INTO audit_logs (
					public_id, actor_user_id, action, target_type, before
				)
				VALUES ($1, $2, 'security.audit', 'fixture', jsonb_build_object($3::text, 'secret'))
			`, publicID, fixture.userID, key); err == nil {
				t.Fatalf("audit snapshot accepted sensitive key %q", key)
			}
		})
	}
}

func containsAny(value string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(value, term) {
			return true
		}
	}
	return false
}
