#!/usr/bin/env bash
set -euo pipefail

fail_usage() {
  printf '%s\n' "$1" >&2
  exit 64
}

: "${AURA_BACKUP_FILE:?AURA_BACKUP_FILE is required}"
: "${AURA_BACKUP_AGE_IDENTITY:?AURA_BACKUP_AGE_IDENTITY is required}"
: "${RESTORE_DATABASE_URL:?RESTORE_DATABASE_URL is required}"
: "${AURA_EXPECTED_SCHEMA_VERSION:?AURA_EXPECTED_SCHEMA_VERSION is required}"
: "${AURA_EXPECTED_ORDER_COUNT:?AURA_EXPECTED_ORDER_COUNT is required}"
: "${AURA_EXPECTED_ORDER_TOTAL_CENTS:?AURA_EXPECTED_ORDER_TOTAL_CENTS is required}"

[[ "$RESTORE_DATABASE_URL" =~ @((localhost|127\.0\.0\.1)(:|/)) ]] || fail_usage "restore database must be localhost"
[[ -f "$AURA_BACKUP_FILE" ]] || fail_usage "backup file does not exist"
[[ -f "${AURA_BACKUP_FILE}.sha256" ]] || fail_usage "backup checksum does not exist"
command -v sha256sum >/dev/null || fail_usage "sha256sum is required"
command -v age >/dev/null || fail_usage "age is required"
command -v psql >/dev/null || fail_usage "psql is required"

work_dir="$(mktemp -d)"
cleanup() {
  rm -rf "$work_dir"
}
trap cleanup EXIT INT TERM

(cd "$(dirname "$AURA_BACKUP_FILE")" && sha256sum -c "$(basename "${AURA_BACKUP_FILE}.sha256")")
age --decrypt --identity "$AURA_BACKUP_AGE_IDENTITY" --output "${work_dir}/restore.sql" "$AURA_BACKUP_FILE"
psql "$RESTORE_DATABASE_URL" -v ON_ERROR_STOP=1 -f "${work_dir}/restore.sql" >/dev/null

case "$AURA_EXPECTED_SCHEMA_VERSION" in
  000005_native_acceptance.sql)
    schema_count="$(psql "$RESTORE_DATABASE_URL" -Atqc "SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name='native_attestations'")"
    [[ "$schema_count" == "1" ]] || fail_usage "expected native_attestations table"
    ;;
  *)
    fail_usage "unsupported expected schema version"
    ;;
esac

order_count="$(psql "$RESTORE_DATABASE_URL" -Atqc "SELECT count(*) FROM orders")"
order_total="$(psql "$RESTORE_DATABASE_URL" -Atqc "SELECT coalesce(sum(total_cents), 0) FROM orders")"
[[ "$order_count" == "$AURA_EXPECTED_ORDER_COUNT" ]] || fail_usage "order count mismatch"
[[ "$order_total" == "$AURA_EXPECTED_ORDER_TOTAL_CENTS" ]] || fail_usage "order total mismatch"

printf 'restore_verified=1\n'
