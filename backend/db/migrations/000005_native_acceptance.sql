CREATE TABLE native_acceptance_attestations (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id uuid NOT NULL UNIQUE CHECK(is_uuid_v7(public_id)),
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  purpose text NOT NULL CHECK(purpose IN('login_probe','payment_sheet_step','order_refresh_step','push_delivery_confirm')),
  native_build_id text NOT NULL,
  native_platform text NOT NULL CHECK(native_platform IN('ios','android')),
  native_device_id_sha256 char(64) NOT NULL CHECK(native_device_id_sha256 ~ '^[a-f0-9]{64}$'),
  challenge_hash char(64) NOT NULL UNIQUE,
  proof_hash char(64),
  token_hash char(64) UNIQUE,
  expires_at timestamptz NOT NULL,
  verified_at timestamptz,
  consumed_at timestamptz,
  closed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK((verified_at IS NULL) = (proof_hash IS NULL)),
  CHECK((verified_at IS NULL) = (token_hash IS NULL)),
  CHECK(consumed_at IS NULL OR (closed_at IS NOT NULL AND verified_at IS NOT NULL))
);
CREATE UNIQUE INDEX native_acceptance_one_open
  ON native_acceptance_attestations(user_id, purpose, native_build_id, native_platform, native_device_id_sha256)
  WHERE closed_at IS NULL;

CREATE TABLE native_flow_step_receipts (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id uuid NOT NULL UNIQUE CHECK(is_uuid_v7(public_id)),
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  order_id bigint NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
  native_acceptance_attestation_id bigint NOT NULL UNIQUE REFERENCES native_acceptance_attestations(id) ON DELETE RESTRICT,
  step text NOT NULL CHECK(step IN('payment_sheet_completed','paid_order_refreshed')),
  native_build_id text NOT NULL,
  native_platform text NOT NULL CHECK(native_platform IN('ios','android')),
  native_device_id_sha256 char(64) NOT NULL CHECK(native_device_id_sha256 ~ '^[a-f0-9]{64}$'),
  native_is_physical boolean NOT NULL CHECK(native_is_physical),
  verified_at timestamptz NOT NULL,
  UNIQUE(order_id, step, native_build_id, native_platform, native_device_id_sha256)
);

CREATE TABLE native_login_probes (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id uuid NOT NULL UNIQUE CHECK(is_uuid_v7(public_id)),
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider text NOT NULL CHECK(provider IN('Apple','Google','Email')),
  result text NOT NULL CHECK(result = 'PASS'),
  native_acceptance_attestation_id bigint NOT NULL UNIQUE REFERENCES native_acceptance_attestations(id) ON DELETE RESTRICT,
  native_build_id text NOT NULL,
  native_platform text NOT NULL CHECK(native_platform IN('ios','android')),
  native_device_id_sha256 char(64) NOT NULL CHECK(native_device_id_sha256 ~ '^[a-f0-9]{64}$'),
  verified_at timestamptz NOT NULL,
  UNIQUE(user_id, provider, native_build_id, native_platform, native_device_id_sha256)
);

CREATE TABLE push_delivery_receipts (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id uuid NOT NULL UNIQUE CHECK(is_uuid_v7(public_id)),
  user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  order_id bigint NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
  device_push_token_id bigint NOT NULL REFERENCES device_push_tokens(id) ON DELETE RESTRICT,
  native_build_id text NOT NULL,
  native_platform text NOT NULL CHECK(native_platform IN('ios','android')),
  native_device_id_sha256 char(64) NOT NULL CHECK(native_device_id_sha256 ~ '^[a-f0-9]{64}$'),
  expo_ticket_id text NOT NULL UNIQUE,
  expo_receipt_id text UNIQUE,
  ticket_status text NOT NULL CHECK(ticket_status IN('pending','ok','error')),
  receipt_status text NOT NULL CHECK(receipt_status IN('pending','ok','error')),
  device_confirmed_at timestamptz,
  delivered_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK((ticket_status = 'ok' AND receipt_status = 'ok' AND device_confirmed_at IS NOT NULL) = (delivered_at IS NOT NULL))
);
