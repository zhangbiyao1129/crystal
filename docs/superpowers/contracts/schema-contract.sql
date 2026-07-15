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
CREATE TYPE payment_status AS ENUM ('created', 'requires_payment', 'succeeded', 'failed', 'cancelled', 'succeeded_after_cancellation');
CREATE TYPE refund_status AS ENUM ('created', 'submitted', 'succeeded', 'failed');
CREATE TYPE outbox_status AS ENUM ('pending', 'leased', 'complete', 'dead');

CREATE FUNCTION is_uuid_v7(value uuid) RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT substring(value::text FROM 15 FOR 1) = '7'
    AND lower(substring(value::text FROM 20 FOR 1)) IN ('8', '9', 'a', 'b')
$$;
CREATE FUNCTION uuid_v7_array_is_safe(values uuid[]) RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT NOT EXISTS (SELECT 1 FROM unnest(values) AS value WHERE NOT is_uuid_v7(value))
$$;

CREATE TABLE users (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)),
  clerk_user_id text NOT NULL UNIQUE,
  email text,
  role user_role NOT NULL DEFAULT 'customer',
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE native_attestations (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)),
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  native_build_id text NOT NULL, native_platform text NOT NULL CHECK(native_platform IN ('ios','android')),
  native_device_id_hash char(64) NOT NULL, challenge_hash char(64) NOT NULL UNIQUE,
  verified_proof_hash char(64) UNIQUE, attestation_token_hash char(64) UNIQUE,
  checkout_quote_public_id uuid, checkout_quote_kind quote_kind,
  expires_at timestamptz NOT NULL, verified_at timestamptz, closed_at timestamptz, consumed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((checkout_quote_public_id IS NULL) = (checkout_quote_kind IS NULL)),
  CHECK ((consumed_at IS NULL) = (checkout_quote_public_id IS NULL)),
  CHECK (checkout_quote_kind IS NULL OR checkout_quote_kind = 'checkout'),
  CHECK (expires_at > created_at),
  CHECK ((verified_at IS NULL) = (verified_proof_hash IS NULL)),
  CHECK ((verified_at IS NULL) = (attestation_token_hash IS NULL)),
  CHECK (closed_at IS NULL OR closed_at >= created_at),
  CHECK (consumed_at IS NULL OR verified_at IS NOT NULL),
  CHECK (consumed_at IS NULL OR closed_at = consumed_at)
);
CREATE UNIQUE INDEX one_open_native_attestation_per_user_device ON native_attestations(user_id, native_build_id, native_platform, native_device_id_hash) WHERE closed_at IS NULL;
CREATE TABLE stones (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)),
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
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)),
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
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)),
  kind quote_kind NOT NULL, design_id bigint REFERENCES designs(id) ON DELETE RESTRICT, cart_public_id uuid CHECK (is_uuid_v7(cart_public_id)),
  shipping_address_public_id uuid CHECK (is_uuid_v7(shipping_address_public_id)), cart_snapshot_hash bytea,
  currency char(3) NOT NULL CHECK (currency = 'USD'), source_quote_public_ids uuid[] NOT NULL DEFAULT '{}' CHECK (uuid_v7_array_is_safe(source_quote_public_ids)),
  item_snapshot jsonb NOT NULL, address_snapshot jsonb, tax_breakdown jsonb,
  stripe_tax_calculation_id text UNIQUE, stripe_tax_transaction_id text UNIQUE,
  subtotal_cents bigint NOT NULL CHECK (subtotal_cents >= 0),
  shipping_cents bigint NOT NULL CHECK (shipping_cents >= 0), tax_cents bigint NOT NULL CHECK (tax_cents >= 0), total_cents bigint NOT NULL CHECK (total_cents = subtotal_cents + shipping_cents + tax_cents),
  expires_at timestamptz NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((kind = 'design' AND design_id IS NOT NULL AND cart_public_id IS NULL AND shipping_address_public_id IS NULL AND stripe_tax_calculation_id IS NULL)
      OR (kind = 'checkout' AND design_id IS NULL AND cart_public_id IS NOT NULL AND shipping_address_public_id IS NOT NULL AND cart_snapshot_hash IS NOT NULL AND stripe_tax_calculation_id IS NOT NULL))
);
CREATE UNIQUE INDEX quotes_public_id_kind_unique ON quotes(public_id, kind);
CREATE TABLE carts (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), user_id bigint NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE cart_items (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), cart_id bigint NOT NULL REFERENCES carts(id) ON DELETE CASCADE, quote_id bigint NOT NULL REFERENCES quotes(id) ON DELETE RESTRICT, quantity integer NOT NULL DEFAULT 1 CHECK (quantity = 1), UNIQUE(cart_id, quote_id));
CREATE TABLE shipping_addresses (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  recipient_name text NOT NULL, line1 text NOT NULL, line2 text, city text NOT NULL, state char(2) NOT NULL, postal_code text NOT NULL, country char(2) NOT NULL CHECK (country = 'US'), phone text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE shipping_rates (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), name text NOT NULL, amount_cents bigint NOT NULL CHECK(amount_cents >= 0), country char(2) NOT NULL CHECK(country = 'US'), active boolean NOT NULL DEFAULT true, created_at timestamptz NOT NULL DEFAULT now());
CREATE UNIQUE INDEX one_active_us_shipping_rate ON shipping_rates(country) WHERE active;
ALTER TABLE quotes ADD CONSTRAINT quotes_cart_public_id_fkey FOREIGN KEY (cart_public_id) REFERENCES carts(public_id) ON DELETE RESTRICT;
ALTER TABLE quotes ADD CONSTRAINT quotes_shipping_address_public_id_fkey FOREIGN KEY (shipping_address_public_id) REFERENCES shipping_addresses(public_id) ON DELETE RESTRICT;
ALTER TABLE native_attestations ADD CONSTRAINT native_attestations_checkout_quote_public_id_fkey FOREIGN KEY (checkout_quote_public_id, checkout_quote_kind) REFERENCES quotes(public_id, kind) ON DELETE RESTRICT;
CREATE TABLE orders (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  status order_status NOT NULL DEFAULT 'pending_payment', currency char(3) NOT NULL CHECK(currency = 'USD'),
  subtotal_cents bigint NOT NULL CHECK(subtotal_cents >= 0), shipping_cents bigint NOT NULL CHECK(shipping_cents >= 0), tax_cents bigint NOT NULL CHECK(tax_cents >= 0), total_cents bigint NOT NULL CHECK(total_cents = subtotal_cents + shipping_cents + tax_cents),
  address_snapshot jsonb NOT NULL, quote_snapshot jsonb NOT NULL,
  native_build_id text, native_platform text CHECK (native_platform IS NULL OR native_platform IN ('ios','android')),
  native_device_id_hash char(64), native_is_physical boolean,
  CHECK ((native_build_id IS NULL) = (native_platform IS NULL)),
  CHECK ((native_build_id IS NULL) = (native_device_id_hash IS NULL)),
  CHECK ((native_build_id IS NULL) = (native_is_physical IS NULL)),
  CHECK (native_is_physical IS DISTINCT FROM false),
  stripe_tax_calculation_id text NOT NULL, stripe_tax_transaction_id text UNIQUE, tax_breakdown jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX orders_one_checkout_quote ON orders((quote_snapshot->>'checkout_quote_id')) WHERE quote_snapshot ? 'checkout_quote_id';
CREATE TABLE order_items (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, order_id bigint NOT NULL REFERENCES orders(id) ON DELETE RESTRICT, stone_id bigint NOT NULL REFERENCES stones(id) ON DELETE RESTRICT, inventory_mode inventory_mode NOT NULL, stone_snapshot jsonb NOT NULL, quantity integer NOT NULL CHECK(quantity > 0), unit_price_cents bigint NOT NULL CHECK(unit_price_cents >= 0));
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
CREATE TABLE payment_attempts (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, order_id bigint NOT NULL REFERENCES orders(id) ON DELETE RESTRICT, provider_idempotency_key text NOT NULL UNIQUE, stripe_payment_intent_id text UNIQUE, status payment_status NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), CHECK ((status = 'created' AND stripe_payment_intent_id IS NULL) OR (status <> 'created' AND stripe_payment_intent_id IS NOT NULL)));
CREATE TABLE webhook_events (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, provider text NOT NULL CHECK(provider = 'stripe'), provider_event_id text NOT NULL, payload jsonb NOT NULL, received_at timestamptz NOT NULL DEFAULT now(), processed_at timestamptz, UNIQUE(provider, provider_event_id));
CREATE TABLE shipments (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), order_id bigint NOT NULL UNIQUE REFERENCES orders(id) ON DELETE RESTRICT, carrier text NOT NULL, tracking_number text NOT NULL, shipped_at timestamptz NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE refunds (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)),
  order_id bigint NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
  amount_cents bigint NOT NULL CHECK(amount_cents > 0), restore_inventory boolean NOT NULL, reason text NOT NULL,
  provider_idempotency_key text NOT NULL UNIQUE, stripe_refund_id text UNIQUE,
  stripe_tax_refund_transaction_id text UNIQUE, status refund_status NOT NULL DEFAULT 'created',
  last_provider_error_code text, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(order_id)
);
CREATE TABLE uploaded_files (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)),
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT, object_key text NOT NULL UNIQUE,
  content_type text NOT NULL CHECK(content_type IN ('image/jpeg','image/png','image/webp')),
  content_length bigint NOT NULL CHECK(content_length BETWEEN 1 AND 10485760),
  sha256 char(64) NOT NULL, status text NOT NULL CHECK(status IN ('pending','uploaded','rejected')) DEFAULT 'pending',
  expires_at timestamptz NOT NULL, uploaded_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((status = 'pending' AND uploaded_at IS NULL) OR (status = 'uploaded' AND uploaded_at IS NOT NULL) OR status = 'rejected')
);
ALTER TABLE stones ADD CONSTRAINT stones_image_file_id_fkey FOREIGN KEY (image_file_id) REFERENCES uploaded_files(id) ON DELETE RESTRICT;
CREATE TABLE device_push_tokens (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token text NOT NULL UNIQUE, platform text NOT NULL CHECK(platform IN ('ios','android')),
  native_build_id text NOT NULL, native_device_id_sha256 char(64) NOT NULL CHECK(native_device_id_sha256 ~ '^[a-f0-9]{64}$'), native_is_physical boolean NOT NULL CHECK(native_is_physical),
  enabled boolean NOT NULL DEFAULT true, last_seen_at timestamptz NOT NULL DEFAULT now(), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(user_id, platform, native_build_id, native_device_id_sha256)
);
CREATE TABLE native_acceptance_attestations (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  purpose text NOT NULL CHECK(purpose IN ('login_probe','payment_sheet_step','order_refresh_step','push_delivery_confirm')), native_build_id text NOT NULL, native_platform text NOT NULL CHECK(native_platform IN ('ios','android')),
  native_device_id_sha256 char(64) NOT NULL CHECK(native_device_id_sha256 ~ '^[a-f0-9]{64}$'), challenge_hash char(64) NOT NULL UNIQUE, proof_hash char(64), token_hash char(64) UNIQUE,
  expires_at timestamptz NOT NULL, verified_at timestamptz, consumed_at timestamptz, closed_at timestamptz,
  CHECK ((verified_at IS NULL) = (proof_hash IS NULL)), CHECK ((verified_at IS NULL) = (token_hash IS NULL)), CHECK (consumed_at IS NULL OR (closed_at IS NOT NULL AND verified_at IS NOT NULL)), created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX native_acceptance_one_open ON native_acceptance_attestations(user_id, purpose, native_build_id, native_platform, native_device_id_sha256) WHERE closed_at IS NULL;
CREATE TABLE native_flow_step_receipts (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  order_id bigint NOT NULL REFERENCES orders(id) ON DELETE RESTRICT, native_acceptance_attestation_id bigint NOT NULL UNIQUE REFERENCES native_acceptance_attestations(id) ON DELETE RESTRICT,
  step text NOT NULL CHECK(step IN ('payment_sheet_completed','paid_order_refreshed')), native_build_id text NOT NULL, native_platform text NOT NULL CHECK(native_platform IN ('ios','android')),
  native_device_id_sha256 char(64) NOT NULL CHECK(native_device_id_sha256 ~ '^[a-f0-9]{64}$'), native_is_physical boolean NOT NULL CHECK(native_is_physical), verified_at timestamptz NOT NULL,
  UNIQUE(order_id, step, native_build_id, native_platform, native_device_id_sha256)
);
CREATE TABLE native_login_probes (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider text NOT NULL CHECK(provider IN ('Apple','Google','Email')), result text NOT NULL CHECK(result = 'PASS'), native_acceptance_attestation_id bigint NOT NULL UNIQUE REFERENCES native_acceptance_attestations(id) ON DELETE RESTRICT, native_build_id text NOT NULL,
  native_platform text NOT NULL CHECK(native_platform IN ('ios','android')), native_device_id_sha256 char(64) NOT NULL CHECK(native_device_id_sha256 ~ '^[a-f0-9]{64}$'), verified_at timestamptz NOT NULL,
  UNIQUE(user_id, provider, native_build_id, native_platform, native_device_id_sha256)
);
CREATE TABLE push_delivery_receipts (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  order_id bigint NOT NULL REFERENCES orders(id) ON DELETE RESTRICT, device_push_token_id bigint NOT NULL REFERENCES device_push_tokens(id) ON DELETE RESTRICT, native_build_id text NOT NULL, native_platform text NOT NULL CHECK(native_platform IN ('ios','android')),
  native_device_id_sha256 char(64) NOT NULL CHECK(native_device_id_sha256 ~ '^[a-f0-9]{64}$'), expo_ticket_id text NOT NULL UNIQUE, expo_receipt_id text UNIQUE,
  ticket_status text NOT NULL CHECK(ticket_status IN ('pending','ok','error')), receipt_status text NOT NULL CHECK(receipt_status IN ('pending','ok','error')), device_confirmed_at timestamptz, delivered_at timestamptz,
  CHECK ((ticket_status = 'ok' AND receipt_status = 'ok' AND device_confirmed_at IS NOT NULL) = (delivered_at IS NOT NULL)), created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE outbox_jobs (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, topic text NOT NULL, payload jsonb NOT NULL, status outbox_status NOT NULL DEFAULT 'pending', attempts integer NOT NULL DEFAULT 0 CHECK(attempts >= 0), available_at timestamptz NOT NULL DEFAULT now(), lease_until timestamptz, created_at timestamptz NOT NULL DEFAULT now(), completed_at timestamptz);
CREATE FUNCTION audit_snapshot_is_safe(snapshot jsonb) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
  SELECT snapshot IS NULL OR (
    jsonb_typeof(snapshot) = 'object'
    AND NOT EXISTS (
      SELECT 1
      FROM jsonb_each(snapshot) AS entry(key, value)
      WHERE key NOT IN ('action','reason','status','role','sku','name','active','inventory_mode','unit_price_cents','amount_cents','on_hand','reserved','available','restore_inventory','carrier','tracking_number','stone_public_id','order_public_id','user_public_id','file_public_id','shipping_rate_public_id')
         OR jsonb_typeof(value) IN ('object','array')
    )
  )
$$;
CREATE TABLE audit_logs (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), actor_user_id bigint REFERENCES users(id) ON DELETE SET NULL, action text NOT NULL, target_type text NOT NULL, target_public_id uuid CHECK (is_uuid_v7(target_public_id)), before jsonb CHECK (audit_snapshot_is_safe(before)), after jsonb CHECK (audit_snapshot_is_safe(after)), created_at timestamptz NOT NULL DEFAULT now());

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
