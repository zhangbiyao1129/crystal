CREATE TYPE user_role AS ENUM ('customer', 'operator', 'admin');

CREATE FUNCTION is_uuid_v7(value uuid) RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT substring(value::text FROM 15 FOR 1) = '7'
    AND lower(substring(value::text FROM 20 FOR 1)) IN ('8', '9', 'a', 'b')
$$;

CREATE TABLE users (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)),
  clerk_user_id text NOT NULL UNIQUE,
  email text,
  role user_role NOT NULL DEFAULT 'customer',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE FUNCTION audit_snapshot_is_safe(snapshot jsonb) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
  SELECT snapshot IS NULL OR (
    jsonb_typeof(snapshot) = 'object'
    AND NOT EXISTS (
      SELECT 1
      FROM jsonb_each(snapshot) AS entry(key, value)
      WHERE key NOT IN ('action', 'reason', 'status', 'role', 'sku', 'name', 'active', 'inventory_mode', 'unit_price_cents', 'amount_cents', 'on_hand', 'reserved', 'available', 'restore_inventory', 'carrier', 'tracking_number', 'stone_public_id', 'order_public_id', 'user_public_id', 'file_public_id', 'shipping_rate_public_id')
        OR jsonb_typeof(value) IN ('object', 'array')
    )
  )
$$;

CREATE TABLE audit_logs (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)),
  actor_user_id bigint REFERENCES users(id) ON DELETE SET NULL,
  action text NOT NULL,
  target_type text NOT NULL,
  target_public_id uuid CHECK (is_uuid_v7(target_public_id)),
  before jsonb CHECK (audit_snapshot_is_safe(before)),
  after jsonb CHECK (audit_snapshot_is_safe(after)),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE FUNCTION set_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$;

CREATE TRIGGER users_set_updated_at
  BEFORE UPDATE ON users
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
