-- create_shipping_address
INSERT INTO shipping_addresses (
    public_id, user_id, recipient_name, line1, line2, city,
    state, postal_code, country, phone
)
VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $10)
RETURNING public_id, user_id, recipient_name, line1, COALESCE(line2, ''),
          city, state, postal_code, country, phone, created_at, updated_at;
