#!/usr/bin/env bash
set -euo pipefail

: "${DATABASE_URL:?DATABASE_URL is required}"
command -v psql >/dev/null || {
  printf '%s\n' "psql is required" >&2
  exit 64
}

old_id="0198f2a0-3b2c-7d4e-8f90-123456789ac3"
new_id="0198f2a0-3b2c-7d4e-8f90-123456789ac4"
cleanup() {
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q <<SQL
DELETE FROM audit_logs WHERE public_id IN ('$old_id', '$new_id');
SQL
}
trap cleanup EXIT INT TERM

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q <<SQL
INSERT INTO audit_logs (public_id, action, target_type, before, after, created_at)
VALUES
  ('$old_id', 'retention_test_old', 'test', '{"status":"old"}', '{"status":"old"}', now() - interval '91 days'),
  ('$new_id', 'retention_test_new', 'test', '{"status":"new"}', '{"status":"new"}', now() - interval '1 day');
SQL

DATABASE_URL="$DATABASE_URL" "$(dirname "$0")/audit-log-retention.sh" >/dev/null
old_count="$(psql "$DATABASE_URL" -Atqc "SELECT count(*) FROM audit_logs WHERE public_id='$old_id'")"
new_count="$(psql "$DATABASE_URL" -Atqc "SELECT count(*) FROM audit_logs WHERE public_id='$new_id'")"
[[ "$old_count" == "0" ]] || { printf '%s\n' "expired audit row remains" >&2; exit 1; }
[[ "$new_count" == "1" ]] || { printf '%s\n' "fresh audit row was deleted" >&2; exit 1; }

DATABASE_URL="$DATABASE_URL" "$(dirname "$0")/audit-log-retention.sh" >/dev/null
printf 'audit_retention_verified=1\n'
