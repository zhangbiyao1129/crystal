-- create_full_refund
INSERT INTO refunds (
    public_id, order_id, amount_cents, restore_inventory, reason,
    provider_idempotency_key
)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING public_id, status, provider_idempotency_key;

-- mark_refund_succeeded
UPDATE refunds
SET status = 'succeeded',
    stripe_refund_id = $2,
    stripe_tax_refund_transaction_id = $3,
    updated_at = now()
WHERE id = $1
  AND status <> 'succeeded';
