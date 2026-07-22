-- Transactional outbox persistence queries.

-- name: EnqueueOutboxJob :exec
INSERT INTO outbox_jobs (topic, payload)
VALUES ($1, $2);

-- name: ClaimOutboxJobs :many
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
RETURNING jobs.id, jobs.topic, jobs.payload, jobs.status,
          jobs.attempts, jobs.available_at, jobs.lease_until,
          jobs.created_at, jobs.completed_at;

-- name: CompleteOutboxJob :exec
UPDATE outbox_jobs
SET status = 'complete',
    lease_until = NULL,
    completed_at = now()
WHERE id = $1 AND status = 'leased';
