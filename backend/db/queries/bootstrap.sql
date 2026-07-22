-- Canonical idempotent bootstrap statements. The cmd/bootstrap-* commands issue
-- these (with generated UUIDv7 public IDs) to seed the initial admin, the single
-- active US shipping rate, and one non-production placeholder catalog entry.

-- name: BootstrapAdmin :exec
INSERT INTO users (public_id, clerk_user_id, email, role)
VALUES ($1, 'aura-bootstrap-admin', 'admin@aura.local', 'admin')
ON CONFLICT (clerk_user_id) DO UPDATE SET role = 'admin';

-- name: BootstrapShippingRate :exec
INSERT INTO shipping_rates (public_id, name, amount_cents, country, active)
SELECT $1, 'Standard US Shipping', 1500, 'US', true
WHERE NOT EXISTS (SELECT 1 FROM shipping_rates WHERE country = 'US' AND active);

-- name: BootstrapPlaceholderUpload :one
INSERT INTO uploaded_files (public_id, user_id, object_key, content_type, content_length, sha256, status, expires_at, uploaded_at)
SELECT $1, u.id, $2, 'image/png', 1024, $3, 'uploaded', now() + interval '100 years', now()
FROM users u ORDER BY u.id LIMIT 1
RETURNING id;

-- name: BootstrapStone :one
INSERT INTO stones (public_id, sku, name, active, inventory_mode, image_file_id)
VALUES ($1, $2, $3, true, 'finite', $4)
RETURNING id;

-- name: BootstrapStonePrice :exec
INSERT INTO stone_prices (stone_id, currency, unit_price_cents, active_from)
VALUES ($1, 'USD', 2500, now());

-- name: BootstrapInventory :exec
INSERT INTO inventory (stone_id, on_hand) VALUES ($1, 100);
