package payment

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type RefundReconciliationFunc func(context.Context) error

func RunRefundReconciliationLoop(ctx context.Context, interval time.Duration, reconcile RefundReconciliationFunc) error {
	if reconcile == nil {
		return errors.New("refund reconciliation function is required")
	}
	if interval <= 0 {
		interval = time.Minute
	}
	if err := reconcile(ctx); err != nil {
		return err
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := reconcile(ctx); err != nil {
				return err
			}
		}
	}
}

func RunSQLRefundReconciliationLoop(
	ctx context.Context,
	pool *pgxpool.Pool,
	interval time.Duration,
	provider RefundReconciliationProvider,
) error {
	return RunRefundReconciliationLoop(ctx, interval, func(ctx context.Context) error {
		_, err := RunSQLRefundReconciliationOnce(ctx, pool, provider)
		return err
	})
}
