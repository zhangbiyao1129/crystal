-- read_idempotency_record
SELECT request_hash, response_status, response_body
FROM idempotency_records
WHERE user_id = $1 AND route = $2 AND idempotency_key = $3;

-- create_idempotency_record
INSERT INTO idempotency_records (
    user_id, route, idempotency_key, request_hash, response_status, response_body
)
VALUES ($1, $2, $3, $4, $5, $6);
