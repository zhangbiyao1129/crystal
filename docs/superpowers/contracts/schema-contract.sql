-- AURA schema contract. This file is the authoritative input for T02 migrations.
-- Generated migrations must preserve every constraint below; migrations add indexes
-- only when the T02 evidence records their EXPLAIN or concurrency-test purpose.
CREATE EXTENSION IF NOT EXISTS btree_gist;
CREATE TYPE user_role AS ENUM ('customer', 'operator', 'admin');
CREATE TYPE inventory_mode AS ENUM ('finite', 'unlimited');
CREATE TYPE design_status AS ENUM ('draft', 'saved');
CREATE TYPE quote_kind AS ENUM ('design', 'checkout');
CREATE TYPE order_status AS ENUM ('pending_payment', 'paid', 'in_production', 'shipped', 'delivered', 'cancelled', 'refunded');
CREATE TYPE reservation_status AS ENUM ('active', 'consumed', 'released', 'expired');
CREATE TYPE payment_status AS ENUM ('created', 'requires_payment', 'succeeded', 'failed', 'cancelled');
CREATE TYPE refund_status AS ENUM ('created', 'submitted', 'succeeded', 'failed');
CREATE TYPE outbox_status AS ENUM ('pending', 'leased', 'complete', 'dead');

CREATE TABLE users (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id uuid NOT NULL UNIQUE,
  clerk_user_id text NOT NULL UNIQUE,
  email text,
  role user_role NOT NULL DEFAULT 'customer',
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE stones (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE,
  sku text NOT NULL UNIQUE, name text NOT NULL, active boolean NOT NULL DEFAULT true,
  inventory_mode inventory_mode NOT NULL, image_file_id bigint NOT NULL UNIQUE,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE stone_prices (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, stone_id bigint NOT NULL REFERENCES stones(id) ON DELETE RESTRICT,
  currency char(3) NOT NULL CHECK (currency = 'USD'), unit_price_cents bigint NOT NULL CHECK (unit_price_cents >= 0),
  active_from timestamptz NOT NULL, active_to timestamptz,
  CHECK (active_to IS NULL OR active_to > active_from),
  UNIQUE (stone_id, currency, active_from)
);
CREATE UNIQUE INDEX one_open_stone_price_per_currency ON stone_prices(stone_id, currency) WHERE active_to IS NULL;
ALTER TABLE stone_prices ADD CONSTRAINT stone_price_intervals_do_not_overlap
  EXCLUDE USING gist (stone_id WITH =, currency WITH =, tstzrange(active_from, active_to, '[)') WITH &&);
CREATE TABLE inventory (
  stone_id bigint PRIMARY KEY REFERENCES stones(id) ON DELETE RESTRICT,
  on_hand integer NOT NULL CHECK (on_hand >= 0), reserved integer NOT NULL DEFAULT 0 CHECK (reserved >= 0 AND reserved <= on_hand),
  version integer NOT NULL DEFAULT 0
);
CREATE TABLE designs (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE,
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE, status design_status NOT NULL DEFAULT 'draft',
  bead_size_mm numeric(4,1) NOT NULL CHECK (bead_size_mm BETWEEN 4 AND 16), wrist_cm numeric(4,1) NOT NULL CHECK (wrist_cm BETWEEN 12 AND 30),
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE design_items (
  design_id bigint NOT NULL REFERENCES designs(id) ON DELETE CASCADE, stone_id bigint NOT NULL REFERENCES stones(id) ON DELETE RESTRICT,
  position smallint NOT NULL CHECK (position BETWEEN 1 AND 3), bead_count integer NOT NULL CHECK (bead_count BETWEEN 1 AND 60),
  PRIMARY KEY (design_id, position), UNIQUE (design_id, stone_id)
);
CREATE TABLE quotes (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE,
  kind quote_kind NOT NULL, design_id bigint REFERENCES designs(id) ON DELETE RESTRICT, cart_public_id uuid,
  shipping_address_public_id uuid, cart_snapshot_hash bytea,
  currency char(3) NOT NULL CHECK (currency = 'USD'), source_quote_public_ids uuid[] NOT NULL DEFAULT '{}',
  item_snapshot jsonb NOT NULL, address_snapshot jsonb, tax_breakdown jsonb,
  stripe_tax_calculation_id text UNIQUE, stripe_tax_transaction_id text UNIQUE,
  subtotal_cents bigint NOT NULL CHECK (subtotal_cents >= 0),
  shipping_cents bigint NOT NULL CHECK (shipping_cents >= 0), tax_cents bigint NOT NULL CHECK (tax_cents >= 0), total_cents bigint NOT NULL CHECK (total_cents = subtotal_cents + shipping_cents + tax_cents),
  expires_at timestamptz NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((kind = 'design' AND design_id IS NOT NULL AND cart_public_id IS NULL AND shipping_address_public_id IS NULL AND stripe_tax_calculation_id IS NULL)
      OR (kind = 'checkout' AND design_id IS NULL AND cart_public_id IS NOT NULL AND shipping_address_public_id IS NOT NULL AND cart_snapshot_hash IS NOT NULL AND stripe_tax_calculation_id IS NOT NULL))
);
CREATE TABLE carts (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE, user_id bigint NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE cart_items (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, cart_id bigint NOT NULL REFERENCES carts(id) ON DELETE CASCADE, quote_id bigint NOT NULL REFERENCES quotes(id) ON DELETE RESTRICT, quantity integer NOT NULL DEFAULT 1 CHECK (quantity = 1), UNIQUE(cart_id, quote_id));
CREATE TABLE shipping_addresses (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  recipient_name text NOT NULL, line1 text NOT NULL, line2 text, city text NOT NULL, state char(2) NOT NULL, postal_code text NOT NULL, country char(2) NOT NULL CHECK (country = 'US'), phone text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE shipping_rates (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, name text NOT NULL, amount_cents bigint NOT NULL CHECK(amount_cents >= 0), country char(2) NOT NULL CHECK(country = 'US'), active boolean NOT NULL DEFAULT true, created_at timestamptz NOT NULL DEFAULT now());
CREATE UNIQUE INDEX one_active_us_shipping_rate ON shipping_rates(country) WHERE active;
CREATE TABLE orders (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE, user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  status order_status NOT NULL DEFAULT 'pending_payment', currency char(3) NOT NULL CHECK(currency = 'USD'),
  subtotal_cents bigint NOT NULL CHECK(subtotal_cents >= 0), shipping_cents bigint NOT NULL CHECK(shipping_cents >= 0), tax_cents bigint NOT NULL CHECK(tax_cents >= 0), total_cents bigint NOT NULL CHECK(total_cents = subtotal_cents + shipping_cents + tax_cents),
  address_snapshot jsonb NOT NULL, quote_snapshot jsonb NOT NULL,
  native_build_id text, native_platform text CHECK (native_platform IS NULL OR native_platform IN ('ios','android')),
  CHECK ((native_build_id IS NULL) = (native_platform IS NULL)),
  stripe_tax_calculation_id text NOT NULL, stripe_tax_transaction_id text UNIQUE, tax_breakdown jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE order_items (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, order_id bigint NOT NULL REFERENCES orders(id) ON DELETE RESTRICT, stone_snapshot jsonb NOT NULL, quantity integer NOT NULL CHECK(quantity > 0), unit_price_cents bigint NOT NULL CHECK(unit_price_cents >= 0));
CREATE TABLE inventory_reservations (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, order_id bigint NOT NULL REFERENCES orders(id) ON DELETE RESTRICT, stone_id bigint NOT NULL REFERENCES stones(id) ON DELETE RESTRICT,
  quantity integer NOT NULL CHECK(quantity > 0), status reservation_status NOT NULL DEFAULT 'active', expires_at timestamptz NOT NULL, released_at timestamptz,
  UNIQUE(order_id, stone_id), CHECK((status IN ('released','expired') AND released_at IS NOT NULL) OR (status IN ('active','consumed') AND released_at IS NULL))
);
CREATE TABLE idempotency_records (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  route text NOT NULL, idempotency_key text NOT NULL CHECK(char_length(idempotency_key) BETWEEN 16 AND 128), request_hash bytea NOT NULL,
  response_status smallint NOT NULL CHECK(response_status BETWEEN 200 AND 599), response_body jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id, route, idempotency_key)
);
CREATE TABLE payment_attempts (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, order_id bigint NOT NULL REFERENCES orders(id) ON DELETE RESTRICT, stripe_payment_intent_id text NOT NULL UNIQUE, status payment_status NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE webhook_events (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, provider text NOT NULL CHECK(provider = 'stripe'), provider_event_id text NOT NULL, payload jsonb NOT NULL, received_at timestamptz NOT NULL DEFAULT now(), processed_at timestamptz, UNIQUE(provider, provider_event_id));
CREATE TABLE shipments (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, order_id bigint NOT NULL UNIQUE REFERENCES orders(id) ON DELETE RESTRICT, carrier text NOT NULL, tracking_number text NOT NULL, shipped_at timestamptz NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE refunds (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE,
  order_id bigint NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
  amount_cents bigint NOT NULL CHECK(amount_cents > 0), restore_inventory boolean NOT NULL, reason text NOT NULL,
  provider_idempotency_key text NOT NULL UNIQUE, stripe_refund_id text UNIQUE,
  stripe_tax_refund_transaction_id text UNIQUE, status refund_status NOT NULL DEFAULT 'created',
  last_provider_error_code text, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(order_id)
);
CREATE TABLE uploaded_files (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE,
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT, object_key text NOT NULL UNIQUE,
  content_type text NOT NULL CHECK(content_type IN ('image/jpeg','image/png','image/webp')),
  content_length bigint NOT NULL CHECK(content_length BETWEEN 1 AND 10485760),
  sha256 char(64) NOT NULL, status text NOT NULL CHECK(status IN ('pending','uploaded','rejected')) DEFAULT 'pending',
  expires_at timestamptz NOT NULL, uploaded_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((status = 'pending' AND uploaded_at IS NULL) OR (status = 'uploaded' AND uploaded_at IS NOT NULL) OR status = 'rejected')
);
ALTER TABLE stones ADD CONSTRAINT stones_image_file_id_fkey FOREIGN KEY (image_file_id) REFERENCES uploaded_files(id) ON DELETE RESTRICT;
CREATE TABLE device_push_tokens (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token text NOT NULL UNIQUE, platform text NOT NULL CHECK(platform IN ('ios','android')),
  enabled boolean NOT NULL DEFAULT true, last_seen_at timestamptz NOT NULL DEFAULT now(), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE outbox_jobs (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, topic text NOT NULL, payload jsonb NOT NULL, status outbox_status NOT NULL DEFAULT 'pending', attempts integer NOT NULL DEFAULT 0 CHECK(attempts >= 0), available_at timestamptz NOT NULL DEFAULT now(), lease_until timestamptz, created_at timestamptz NOT NULL DEFAULT now(), completed_at timestamptz);
CREATE TABLE audit_logs (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, actor_user_id bigint REFERENCES users(id) ON DELETE SET NULL, action text NOT NULL, target_type text NOT NULL, target_public_id uuid, before jsonb, after jsonb, created_at timestamptz NOT NULL DEFAULT now());

CREATE FUNCTION set_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN NEW.updated_at = now(); RETURN NEW; END;
$$;
CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER stones_set_updated_at BEFORE UPDATE ON stones FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER designs_set_updated_at BEFORE UPDATE ON designs FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER carts_set_updated_at BEFORE UPDATE ON carts FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER shipping_addresses_set_updated_at BEFORE UPDATE ON shipping_addresses FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER orders_set_updated_at BEFORE UPDATE ON orders FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER payment_attempts_set_updated_at BEFORE UPDATE ON payment_attempts FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER refunds_set_updated_at BEFORE UPDATE ON refunds FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER device_push_tokens_set_updated_at BEFORE UPDATE ON device_push_tokens FOR EACH ROW EXECUTE FUNCTION set_updated_at();
