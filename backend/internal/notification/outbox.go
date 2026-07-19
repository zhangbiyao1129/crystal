package notification

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidOutboxTopic = errors.New("outbox topic is required")
	ErrOutboxJobNotLeased = errors.New("outbox job is not leased")
)

type Executor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type Job struct {
	ID          int64
	Topic       string
	Payload     json.RawMessage
	Status      string
	Attempts    int
	AvailableAt time.Time
	LeaseUntil  *time.Time
	CreatedAt   time.Time
	CompletedAt *time.Time
}

type SQLStore struct {
	pool *pgxpool.Pool
}

func NewSQLStore(pool *pgxpool.Pool) *SQLStore {
	return &SQLStore{pool: pool}
}

func EnqueueTx(ctx context.Context, tx Executor, topic string, payload any) error {
	if strings.TrimSpace(topic) == "" {
		return ErrInvalidOutboxTopic
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO outbox_jobs (topic, payload)
		VALUES ($1, $2)
	`, topic, payloadJSON)
	return err
}

func (s *SQLStore) Enqueue(ctx context.Context, topic string, payload any) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := EnqueueTx(ctx, tx, topic, payload); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *SQLStore) Claim(ctx context.Context, limit int, lease time.Duration) ([]Job, error) {
	if limit <= 0 {
		return []Job{}, nil
	}
	if lease <= 0 {
		lease = time.Minute
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		WITH candidates AS (
			SELECT id
			FROM outbox_jobs
			WHERE (status = 'pending' AND available_at <= now())
			   OR (status = 'leased' AND lease_until <= now())
			ORDER BY id
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE outbox_jobs AS jobs
		SET status = 'leased',
		    attempts = jobs.attempts + 1,
		    lease_until = now() + make_interval(secs => $2::double precision)
		FROM candidates
		WHERE jobs.id = candidates.id
		RETURNING jobs.id, jobs.topic, jobs.payload, jobs.status::text,
		          jobs.attempts, jobs.available_at, jobs.lease_until,
		          jobs.created_at, jobs.completed_at
	`, limit, math.Ceil(lease.Seconds()))
	if err != nil {
		return nil, err
	}

	jobs := make([]Job, 0, limit)
	for rows.Next() {
		var (
			job     Job
			payload []byte
		)
		if err := rows.Scan(
			&job.ID,
			&job.Topic,
			&payload,
			&job.Status,
			&job.Attempts,
			&job.AvailableAt,
			&job.LeaseUntil,
			&job.CreatedAt,
			&job.CompletedAt,
		); err != nil {
			rows.Close()
			return nil, err
		}
		job.Payload = append(job.Payload[:0], payload...)
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return jobs, nil
}

func (s *SQLStore) Complete(ctx context.Context, jobID int64) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE outbox_jobs
		SET status = 'complete',
		    lease_until = NULL,
		    completed_at = now()
		WHERE id = $1 AND status = 'leased'
	`, jobID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrOutboxJobNotLeased
	}
	return nil
}

func (s *SQLStore) Fail(ctx context.Context, jobID int64, maxAttempts int, backoff time.Duration) error {
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	if backoff < 0 {
		backoff = 0
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE outbox_jobs
		SET status = CASE WHEN attempts >= $2 THEN 'dead'::outbox_status ELSE 'pending'::outbox_status END,
		    lease_until = NULL,
		    available_at = CASE
		      WHEN attempts >= $2 THEN available_at
		      ELSE now() + make_interval(secs => $3::double precision)
		    END
		WHERE id = $1 AND status = 'leased'
	`, jobID, maxAttempts, math.Ceil(backoff.Seconds()))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrOutboxJobNotLeased
	}
	return nil
}

var _ interface {
	Enqueue(context.Context, string, any) error
	Claim(context.Context, int, time.Duration) ([]Job, error)
	Complete(context.Context, int64) error
	Fail(context.Context, int64, int, time.Duration) error
} = (*SQLStore)(nil)
