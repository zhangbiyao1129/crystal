package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/zhangxiuzi/crystal/backend/internal/order"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
)

func TestM5SQLAdminOrderTransitionWritesAuditAndOutbox(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	_, orderPublicID := insertM4Order(t, env.pool, fixture, "paid", 100)
	service := order.NewSQLAdminStatusService(env.pool)

	result, err := service.Transition(
		context.Background(),
		order.AdminStatusActor{UserID: fixture.userID, Role: "admin"},
		orderPublicID,
		order.OrderInProduction,
		"production started",
	)
	if err != nil {
		t.Fatalf("transition paid order: %v", err)
	}
	if result.ID != orderPublicID || result.Status != order.OrderInProduction {
		t.Fatalf("transition result = %+v, want order in production", result)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM orders WHERE public_id = $1", orderPublicID); got != "in_production" {
		t.Fatalf("order status = %q, want in_production", got)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*)
		FROM audit_logs
		WHERE action = 'order.status_changed'
		  AND target_public_id = $1
		  AND actor_user_id = $2
		  AND before = '{"status":"paid"}'::jsonb
		  AND after = '{"reason":"production started","status":"in_production"}'::jsonb
	`, orderPublicID, fixture.userID); got != 1 {
		t.Fatalf("matching audit logs = %d, want 1", got)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*)
		FROM outbox_jobs
		WHERE topic = 'order.status_changed'
		  AND payload->>'order_id' = $1
		  AND payload->>'status' = 'in_production'
	`, orderPublicID.String()); got != 1 {
		t.Fatalf("matching outbox jobs = %d, want 1", got)
	}
}

func TestM5SQLAdminOrderTransitionRejectsIllegalStateWithoutSideEffects(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	_, orderPublicID := insertM4Order(t, env.pool, fixture, "paid", 100)
	service := order.NewSQLAdminStatusService(env.pool)

	_, err := service.Transition(
		context.Background(),
		order.AdminStatusActor{UserID: fixture.userID, Role: "admin"},
		orderPublicID,
		order.OrderDelivered,
		"skip fulfillment",
	)
	if !errors.Is(err, order.ErrInvalidAdminTransition) {
		t.Fatalf("illegal transition error = %v, want ErrInvalidAdminTransition", err)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM orders WHERE public_id = $1", orderPublicID); got != "paid" {
		t.Fatalf("order status = %q, want paid", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM audit_logs WHERE target_public_id = $1", orderPublicID); got != 0 {
		t.Fatalf("audit rows = %d, want 0", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM outbox_jobs"); got != 0 {
		t.Fatalf("outbox rows = %d, want 0", got)
	}
}

func TestM5SQLAdminOrderTransitionIdempotencyReplaysWithoutDuplicateSideEffects(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	_, orderPublicID := insertM4Order(t, env.pool, fixture, "paid", 100)
	service := order.NewSQLAdminStatusService(env.pool)
	ctx := httpx.WithIdempotencyRequest(context.Background(), httpx.IdempotencyRequest{
		UserID:      fixture.userID,
		Route:       "PATCH /admin/orders/" + orderPublicID.String() + "/status",
		Key:         "admin-transition-key-01",
		RequestHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})

	first, err := service.Transition(
		ctx,
		order.AdminStatusActor{UserID: fixture.userID, Role: "admin"},
		orderPublicID,
		order.OrderInProduction,
		"production started",
	)
	if err != nil {
		t.Fatalf("first transition: %v", err)
	}
	second, err := service.Transition(
		ctx,
		order.AdminStatusActor{UserID: fixture.userID, Role: "admin"},
		orderPublicID,
		order.OrderInProduction,
		"production started",
	)
	if err != nil {
		t.Fatalf("replayed transition: %v", err)
	}
	if second != first {
		t.Fatalf("replayed result = %+v, want %+v", second, first)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM audit_logs WHERE target_public_id = $1", orderPublicID); got != 1 {
		t.Fatalf("audit rows = %d, want 1", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM outbox_jobs WHERE topic = 'order.status_changed'"); got != 1 {
		t.Fatalf("outbox rows = %d, want 1", got)
	}
}
