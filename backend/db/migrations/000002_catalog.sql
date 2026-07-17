CREATE EXTENSION IF NOT EXISTS btree_gist;
CREATE TYPE inventory_mode AS ENUM ('finite', 'unlimited');
CREATE TYPE design_status AS ENUM ('draft', 'saved');
CREATE TYPE quote_kind AS ENUM ('design', 'checkout');
CREATE TYPE order_status AS ENUM ('pending_payment', 'paid', 'in_production', 'shipped', 'delivered', 'cancelled', 'refunded');
CREATE TYPE reservation_status AS ENUM ('active', 'consumed', 'released', 'expired');
CREATE TYPE payment_status AS ENUM ('created', 'requires_payment', 'succeeded', 'failed', 'cancelled', 'succeeded_after_cancellation');
CREATE TYPE refund_status AS ENUM ('created', 'submitted', 'succeeded', 'failed');
CREATE TYPE outbox_status AS ENUM ('pending', 'leased', 'complete', 'dead');
CREATE FUNCTION is_uuid_v7(value uuid) RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$ SELECT substring(value::text FROM 15 FOR 1) = '7' AND lower(substring(value::text FROM 20 FOR 1)) IN ('8','9','a','b') $$;
CREATE FUNCTION uuid_v7_array_is_safe(values uuid[]) RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$ SELECT NOT EXISTS (SELECT 1 FROM unnest(values) AS value WHERE NOT is_uuid_v7(value)) $$;
CREATE TABLE stones (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK (is_uuid_v7(public_id)), sku text NOT NULL UNIQUE, name text NOT NULL, active boolean NOT NULL DEFAULT true, inventory_mode inventory_mode NOT NULL, image_file_id bigint NOT NULL UNIQUE, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE stone_prices (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, stone_id bigint NOT NULL REFERENCES stones(id) ON DELETE RESTRICT, currency char(3) NOT NULL CHECK(currency='USD'), unit_price_cents bigint NOT NULL CHECK(unit_price_cents>=0), active_from timestamptz NOT NULL, active_to timestamptz, CHECK(active_to IS NULL OR active_to>active_from), UNIQUE(stone_id,currency,active_from));
CREATE UNIQUE INDEX one_open_stone_price_per_currency ON stone_prices(stone_id,currency) WHERE active_to IS NULL;
ALTER TABLE stone_prices ADD CONSTRAINT stone_price_intervals_do_not_overlap EXCLUDE USING gist (stone_id WITH =, currency WITH =, tstzrange(active_from,active_to,'[)') WITH &&);
CREATE TABLE inventory (stone_id bigint PRIMARY KEY REFERENCES stones(id) ON DELETE RESTRICT, on_hand integer NOT NULL CHECK(on_hand>=0), reserved integer NOT NULL DEFAULT 0 CHECK(reserved>=0 AND reserved<=on_hand), version integer NOT NULL DEFAULT 0);
CREATE TABLE designs (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, public_id uuid NOT NULL UNIQUE CHECK(is_uuid_v7(public_id)), user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE, status design_status NOT NULL DEFAULT 'draft', bead_size_mm numeric(4,1) NOT NULL CHECK(bead_size_mm BETWEEN 4 AND 16), wrist_cm numeric(4,1) NOT NULL CHECK(wrist_cm BETWEEN 12 AND 30), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE design_items (design_id bigint NOT NULL REFERENCES designs(id) ON DELETE CASCADE, stone_id bigint NOT NULL REFERENCES stones(id) ON DELETE RESTRICT, position smallint NOT NULL CHECK(position BETWEEN 1 AND 3), bead_count integer NOT NULL CHECK(bead_count BETWEEN 1 AND 60), PRIMARY KEY(design_id,position), UNIQUE(design_id,stone_id));
