-- Cart persistence queries used by the T04 cart service.

-- name: EnsureCart :one
INSERT INTO carts (public_id, user_id)
VALUES ($1, $2)
ON CONFLICT (user_id)
DO UPDATE SET updated_at = now()
RETURNING id, public_id;

-- name: ListOwnedCartItems :many
SELECT ci.public_id, q.public_id, q.kind, d.public_id, q.item_snapshot,
       q.currency, q.subtotal_cents, q.shipping_cents, q.tax_cents,
       q.total_cents, q.expires_at
FROM cart_items ci
JOIN quotes q ON q.id = ci.quote_id
JOIN designs d ON d.id = q.design_id
WHERE ci.cart_id = $1
ORDER BY ci.id;

-- name: OwnedDesignQuotes :many
SELECT q.public_id, q.kind, d.public_id, q.item_snapshot, q.currency,
       q.subtotal_cents, q.shipping_cents, q.tax_cents, q.total_cents, q.expires_at
FROM quotes q
JOIN designs d ON d.id = q.design_id
WHERE q.kind = 'design' AND d.user_id = $1 AND q.public_id = ANY($2::uuid[]);
