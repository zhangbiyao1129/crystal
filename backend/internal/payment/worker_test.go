package payment

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestRefundReconciliationWorkerRunsImmediatelyAndOnTicker(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls atomic.Int32
	err := RunRefundReconciliationLoop(ctx, 5*time.Millisecond, func(context.Context) error {
		if calls.Add(1) >= 3 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("worker error = %v, want context.Canceled", err)
	}
	if got := calls.Load(); got < 3 {
		t.Fatalf("worker calls = %d, want immediate call plus ticker calls", got)
	}
}
