package integration

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/admin"
)

func TestM5SQLShippingRateReplacementIsAtomic(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	oldID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abf")
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO shipping_rates (public_id, name, amount_cents, country, active)
		VALUES ($1, 'Standard', 500, 'US', true)
	`, oldID); err != nil {
		t.Fatalf("seed shipping rate: %v", err)
	}

	result, err := admin.NewSQLShippingService(env.pool).ReplaceUSRate(
		context.Background(),
		admin.Actor{UserID: fixture.userID, Role: "admin"},
		admin.ShippingRateInput{Name: "Priority", AmountCents: 1200, Reason: "carrier update"},
	)
	if err != nil {
		t.Fatalf("replace shipping rate: %v", err)
	}
	if result.Name != "Priority" || result.AmountCents != 1200 || !result.Active {
		t.Fatalf("shipping result = %+v, want active priority rate", result)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM shipping_rates WHERE country='US' AND active"); got != 1 {
		t.Fatalf("active US rates = %d, want 1", got)
	}
	if got := queryM4String(t, env.pool, "SELECT active::text FROM shipping_rates WHERE public_id = $1", oldID); got != "false" {
		t.Fatalf("old rate active = %q, want false", got)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*)
		FROM audit_logs
		WHERE action = 'shipping_rate.replaced'
		  AND actor_user_id = $1
		  AND after->>'amount_cents' = '1200'
	`, fixture.userID); got != 1 {
		t.Fatalf("shipping audit rows = %d, want 1", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM outbox_jobs WHERE topic = 'shipping_rate.replaced'"); got != 1 {
		t.Fatalf("shipping outbox rows = %d, want 1", got)
	}
}
