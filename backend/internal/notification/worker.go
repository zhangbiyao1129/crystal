package notification

import (
	"context"
	"errors"
	"math"
	"time"
)

var (
	ErrWorkerStoreRequired   = errors.New("notification worker store is required")
	ErrWorkerHandlerRequired = errors.New("notification worker handler is required")
)

type WorkerStore interface {
	Claim(context.Context, int, time.Duration) ([]Job, error)
	Complete(context.Context, int64) error
	Fail(context.Context, int64, int, time.Duration) error
}

type JobHandler func(context.Context, Job) error

type WorkerOptions struct {
	BatchSize   int
	Lease       time.Duration
	MaxAttempts int
	Backoff     time.Duration
	Interval    time.Duration
}

type Worker struct {
	store   WorkerStore
	handler JobHandler
	options WorkerOptions
}

func NewWorker(store WorkerStore, handler JobHandler, options WorkerOptions) *Worker {
	if options.BatchSize <= 0 {
		options.BatchSize = 10
	}
	if options.Lease <= 0 {
		options.Lease = time.Minute
	}
	if options.MaxAttempts <= 0 {
		options.MaxAttempts = 5
	}
	if options.Backoff <= 0 {
		options.Backoff = time.Second
	}
	if options.Interval <= 0 {
		options.Interval = time.Second
	}
	return &Worker{store: store, handler: handler, options: options}
}

func (w *Worker) RunOnce(ctx context.Context) error {
	if w == nil || w.store == nil {
		return ErrWorkerStoreRequired
	}
	if w.handler == nil {
		return ErrWorkerHandlerRequired
	}
	jobs, err := w.store.Claim(ctx, w.options.BatchSize, w.options.Lease)
	if err != nil {
		return err
	}
	var firstErr error
	for _, job := range jobs {
		if err := w.handler(ctx, job); err != nil {
			backoff := retryBackoff(w.options.Backoff, job.Attempts)
			if failErr := w.store.Fail(ctx, job.ID, w.options.MaxAttempts, backoff); failErr != nil && firstErr == nil {
				firstErr = failErr
			}
			continue
		}
		if err := w.store.Complete(ctx, job.ID); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (w *Worker) Run(ctx context.Context) error {
	if err := w.RunOnce(ctx); err != nil {
		return err
	}
	ticker := time.NewTicker(w.options.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := w.RunOnce(ctx); err != nil {
				return err
			}
		}
	}
}

func retryBackoff(base time.Duration, attempts int) time.Duration {
	if attempts <= 1 {
		return base
	}
	seconds := float64(base) * math.Pow(2, float64(attempts-1))
	if seconds > float64(time.Hour) {
		return time.Hour
	}
	return time.Duration(seconds)
}
