-- Design quote persistence queries used by the T04 quote service.

-- name: LoadDesignForQuote :one
SELECT d.id, d.public_id,
       jsonb_agg(jsonb_build_object(
           'stone_id', s.public_id,
           'position', di.position,
           'bead_count', di.bead_count,
           'unit_price_cents', sp.unit_price_cents
       ) ORDER BY di.position) AS item_snapshot
FROM designs d
JOIN design_items di ON di.design_id = d.id
JOIN stones s ON s.id = di.stone_id
LEFT JOIN stone_prices sp
  ON sp.stone_id = s.id
 AND sp.currency = 'USD'
 AND sp.active_to IS NULL
WHERE d.user_id = $1 AND d.public_id = $2
GROUP BY d.id, d.public_id
HAVING bool_and(s.active) AND count(sp.id) = count(di.design_id);

-- name: CreateDesignQuote :one
INSERT INTO quotes (
    public_id, kind, design_id, currency, item_snapshot,
    subtotal_cents, shipping_cents, tax_cents, total_cents, expires_at
)
SELECT $1, 'design', d.id, $2, $3, $4, $5, $6, $7, $8
FROM designs d
WHERE d.public_id = $9
RETURNING public_id, kind, item_snapshot, currency,
          subtotal_cents, shipping_cents, tax_cents, total_cents, expires_at;

-- name: GetOwnedDesignQuote :one
SELECT q.public_id, q.kind, d.public_id AS design_public_id, q.item_snapshot,
       q.currency, q.subtotal_cents, q.shipping_cents, q.tax_cents,
       q.total_cents, q.expires_at
FROM quotes q
JOIN designs d ON d.id = q.design_id
WHERE q.kind = 'design' AND q.public_id = $1 AND d.user_id = $2;
