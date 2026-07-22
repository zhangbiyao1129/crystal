-- reserve_inventory_lock
SELECT on_hand - reserved
FROM inventory
WHERE stone_id = $1
FOR UPDATE;

-- increment_inventory_reserved
UPDATE inventory
SET reserved = reserved + $2,
    version = version + 1
WHERE stone_id = $1;

-- create_inventory_reservation
INSERT INTO inventory_reservations (order_id, stone_id, quantity, expires_at)
VALUES ($1, $2, $3, $4);

-- find_expired_pending_reservations
SELECT ir.id, ir.order_id, ir.stone_id, ir.quantity
FROM inventory_reservations ir
JOIN orders o ON o.id = ir.order_id
WHERE ir.status = 'active'
  AND ir.expires_at <= now()
  AND o.status = 'pending_payment'
  AND NOT EXISTS (
    SELECT 1
    FROM payment_attempts pa
    WHERE pa.order_id = o.id AND pa.status = 'failed'
  )
FOR UPDATE OF ir, o SKIP LOCKED;

-- expire_reservation_release_inventory
UPDATE inventory
SET reserved = reserved - $2,
    version = version + 1
WHERE stone_id = $1
  AND reserved >= $2;

UPDATE inventory_reservations
SET status = 'expired',
    released_at = now()
WHERE id = $1
  AND status = 'active';
