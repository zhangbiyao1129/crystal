-- Design persistence queries used by the T04 design service.

-- name: CreateDesign :one
INSERT INTO designs (public_id, user_id, status, bead_size_mm, wrist_cm)
VALUES ($1, $2, 'draft', $3, $4)
RETURNING id, public_id, user_id, status, bead_size_mm, wrist_cm;

-- name: GetOwnedDesign :one
SELECT id, public_id, user_id, status, bead_size_mm, wrist_cm
FROM designs
WHERE user_id = $1 AND public_id = $2;

-- name: ListOwnedDesigns :many
SELECT id, public_id, user_id, status, bead_size_mm, wrist_cm
FROM designs
WHERE user_id = $1 AND ($2::uuid IS NULL OR public_id > $2)
ORDER BY public_id
LIMIT $3;

-- name: UpdateOwnedDesign :one
UPDATE designs
SET status = 'saved', bead_size_mm = $1, wrist_cm = $2
WHERE public_id = $3 AND user_id = $4
RETURNING id, public_id, user_id, status, bead_size_mm, wrist_cm;

-- name: DeleteDesignItems :exec
DELETE FROM design_items WHERE design_id = $1;

-- name: InsertDesignItem :exec
INSERT INTO design_items (design_id, stone_id, position, bead_count)
SELECT $1, s.id, $3, $4
FROM stones s
WHERE s.public_id = $2 AND s.active;

-- name: ListDesignItems :many
SELECT s.public_id, di.position, di.bead_count
FROM design_items di
JOIN stones s ON s.id = di.stone_id
WHERE di.design_id = $1
ORDER BY di.position;
