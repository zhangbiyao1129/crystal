-- name: GetUserByClerkUserID :one
SELECT id, public_id, clerk_user_id, email, role, created_at, updated_at
FROM users
WHERE clerk_user_id = $1;
