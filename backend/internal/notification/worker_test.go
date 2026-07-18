package notification

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeWorkerStore struct {
	job       Job
	completed bool
	failed    int
	dead      bool
}

func (s *fakeWorkerStore) Claim(context.Context, int, time.Duration) ([]Job, error) {
	if s.job.Status == "complete" || s.dead {
		return nil, nil
	}
	s.job.Status = "leased"
	s.job.Attempts++
	return []Job{s.job}, nil
}

func (s *fakeWorkerStore) Complete(context.Context, int64) error {
	s.completed = true
	s.job.Status = "complete"
	return nil
}

func (s *fakeWorkerStore) Fail(_ context.Context, _ int64, maxAttempts int, _ time.Duration) error {
	s.failed++
	if s.job.Attempts >= maxAttempts {
		s.dead = true
		s.job.Status = "dead"
		return nil
	}
	s.job.Status = "pending"
	return nil
}

func TestWorkerRetryAndDeadLetter(t *testing.T) {
	store := &fakeWorkerStore{
		job: Job{ID: 41, Topic: "notification.email", Status: "pending"},
	}
	worker := NewWorker(store, func(context.Context, Job) error {
		return errors.New("provider unavailable")
	}, WorkerOptions{
		BatchSize:   1,
		Lease:       time.Second,
		MaxAttempts: 3,
		Backoff:     time.Millisecond,
	})

	for attempt := 0; attempt < 3; attempt++ {
		if err := worker.RunOnce(context.Background()); err != nil {
			t.Fatalf("RunOnce() attempt %d error = %v", attempt+1, err)
		}
	}
	if store.failed != 3 {
		t.Fatalf("failed attempts = %d, want 3", store.failed)
	}
	if !store.dead || store.job.Status != "dead" {
		t.Fatalf("job = %+v dead=%v, want dead letter", store.job, store.dead)
	}
	if store.completed {
		t.Fatal("failed job was completed")
	}
}
