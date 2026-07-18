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
