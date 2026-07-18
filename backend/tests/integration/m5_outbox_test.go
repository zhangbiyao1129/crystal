package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zhangxiuzi/crystal/backend/internal/notification"
)

func TestM5SQLTransactionalOutbox(t *testing.T) {
	env := newM4TestEnv(t)
	store := notification.NewSQLStore(env.pool)
	ctx := context.Background()

	rollbackTx, err := env.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin rollback transaction: %v", err)
	}
	if err := notification.EnqueueTx(ctx, rollbackTx, "notification.rollback", map[string]any{"value": "discard"}); err != nil {
		t.Fatalf("enqueue rollback job: %v", err)
	}
	if err := rollbackTx.Rollback(ctx); err != nil {
		t.Fatalf("rollback outbox transaction: %v", err)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM outbox_jobs"); got != 0 {
		t.Fatalf("outbox rows after rollback = %d, want 0", got)
	}

	commitTx, err := env.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin commit transaction: %v", err)
	}
	if err := notification.EnqueueTx(ctx, commitTx, "notification.commit", map[string]any{"value": "keep"}); err != nil {
		t.Fatalf("enqueue committed job: %v", err)
	}
	if err := commitTx.Commit(ctx); err != nil {
		t.Fatalf("commit outbox transaction: %v", err)
	}

	jobs, err := store.Claim(ctx, 1, time.Minute)
	if err != nil {
		t.Fatalf("claim outbox job: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("claimed jobs = %d, want 1", len(jobs))
	}
	if jobs[0].Topic != "notification.commit" || jobs[0].Status != "leased" || jobs[0].Attempts != 1 {
		t.Fatalf("claimed job = %+v, want committed leased job with one attempt", jobs[0])
	}

	if jobs, err := store.Claim(ctx, 1, time.Minute); err != nil {
		t.Fatalf("claim leased job again: %v", err)
	} else if len(jobs) != 0 {
		t.Fatalf("immediately reclaimed jobs = %d, want 0", len(jobs))
	}

	if _, err := env.pool.Exec(ctx, `
		UPDATE outbox_jobs
		SET lease_until = now() - interval '1 second'
		WHERE id = $1
	`, jobs[0].ID); err != nil {
		t.Fatalf("expire lease: %v", err)
	}
	reclaimed, err := store.Claim(ctx, 1, time.Minute)
	if err != nil {
		t.Fatalf("reclaim expired lease: %v", err)
	}
	if len(reclaimed) != 1 || reclaimed[0].ID != jobs[0].ID || reclaimed[0].Attempts != 2 {
		t.Fatalf("reclaimed jobs = %+v, want same job with two attempts", reclaimed)
	}
	if err := store.Complete(ctx, reclaimed[0].ID); err != nil {
		t.Fatalf("complete outbox job: %v", err)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM outbox_jobs WHERE status = 'complete'"); got != 1 {
		t.Fatalf("completed outbox rows = %d, want 1", got)
	}
	if jobs, err := store.Claim(ctx, 1, time.Minute); err != nil {
		t.Fatalf("claim completed job: %v", err)
	} else if len(jobs) != 0 {
		t.Fatalf("reclaimed completed jobs = %d, want 0", len(jobs))
	}
}

func TestM5SQLWorkerRetryAndDeadLetter(t *testing.T) {
	env := newM4TestEnv(t)
	store := notification.NewSQLStore(env.pool)
	ctx := context.Background()
	if err := store.Enqueue(ctx, "notification.email", map[string]any{"order_id": "0198f2a0-3b2c-7d4e-8f90-123456789abc"}); err != nil {
		t.Fatalf("enqueue worker job: %v", err)
	}
	worker := notification.NewWorker(store, func(context.Context, notification.Job) error {
		return errors.New("provider unavailable")
	}, notification.WorkerOptions{
		BatchSize:   1,
		Lease:       time.Second,
		MaxAttempts: 3,
		Backoff:     time.Nanosecond,
	})

	for attempt := 0; attempt < 3; attempt++ {
		if err := worker.RunOnce(ctx); err != nil {
			t.Fatalf("worker attempt %d: %v", attempt+1, err)
		}
		if attempt < 2 {
			if _, err := env.pool.Exec(ctx, `
				UPDATE outbox_jobs
				SET available_at = now() - interval '1 second'
				WHERE status = 'pending'
			`); err != nil {
				t.Fatalf("release retry attempt %d: %v", attempt+1, err)
			}
		}
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM outbox_jobs WHERE status = 'dead' AND attempts = 3"); got != 1 {
		t.Fatalf("dead outbox rows = %d, want 1", got)
	}
	if jobs, err := store.Claim(ctx, 1, time.Second); err != nil {
		t.Fatalf("claim dead job: %v", err)
	} else if len(jobs) != 0 {
		t.Fatalf("claimed dead jobs = %d, want 0", len(jobs))
	}
}
