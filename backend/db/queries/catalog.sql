-- Catalog read queries used by the T04 catalog and quote services.

-- name: FindStoneWithActivePrice :one
SELECT s.public_id, s.sku, s.name, s.active, s.inventory_mode,
       p.currency, p.unit_price_cents
FROM stones s
JOIN stone_prices p ON p.stone_id = s.id
WHERE s.public_id = $1 AND p.active_to IS NULL;

-- name: ListActiveStones :many
SELECT s.public_id, s.sku, s.name, s.active, s.inventory_mode,
       p.currency, p.unit_price_cents
FROM stones s
JOIN stone_prices p ON p.stone_id = s.id
WHERE s.active AND p.active_to IS NULL
  AND ($1::uuid IS NULL OR s.public_id > $1)
ORDER BY s.public_id
LIMIT $2;
