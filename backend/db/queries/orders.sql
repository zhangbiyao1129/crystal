-- create_pending_payment_order
INSERT INTO orders (
    public_id, user_id, status, currency, subtotal_cents, shipping_cents,
    tax_cents, total_cents, address_snapshot, quote_snapshot,
    stripe_tax_calculation_id, tax_breakdown
)
VALUES ($1, $2, 'pending_payment', 'USD', $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, public_id, status, total_cents;
