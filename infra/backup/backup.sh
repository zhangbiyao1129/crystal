#!/usr/bin/env bash
set -euo pipefail

fail_usage() {
  printf '%s\n' "$1" >&2
  exit 64
}

: "${DATABASE_URL:?DATABASE_URL is required}"
: "${AURA_BACKUP_DIR:?AURA_BACKUP_DIR is required}"
: "${AURA_BACKUP_AGE_RECIPIENT:?AURA_BACKUP_AGE_RECIPIENT is required}"

[[ -d "$AURA_BACKUP_DIR" ]] || fail_usage "backup directory does not exist"
command -v pg_dump >/dev/null || fail_usage "pg_dump is required"
command -v age >/dev/null || fail_usage "age is required"
command -v sha256sum >/dev/null || fail_usage "sha256sum is required"

retention_days="${AURA_BACKUP_RETENTION_DAYS:-30}"
[[ "$retention_days" =~ ^[0-9]+$ ]] || fail_usage "AURA_BACKUP_RETENTION_DAYS must be an integer"

work_dir="$(mktemp -d "${AURA_BACKUP_DIR%/}/.backup.XXXXXX")"
cleanup() {
  rm -rf "$work_dir"
}
trap cleanup EXIT INT TERM

timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
output="${AURA_BACKUP_DIR%/}/aura-${timestamp}.sql.age"
checksum="${output}.sha256"

pg_dump --format=plain --no-owner --no-privileges "$DATABASE_URL" > "${work_dir}/backup.sql"
age --encrypt --recipient "$AURA_BACKUP_AGE_RECIPIENT" --output "${work_dir}/backup.sql.age" "${work_dir}/backup.sql"
sha256sum "${work_dir}/backup.sql.age" > "${work_dir}/backup.sql.age.sha256"

mv "${work_dir}/backup.sql.age" "$output"
mv "${work_dir}/backup.sql.age.sha256" "$checksum"

find "$AURA_BACKUP_DIR" -maxdepth 1 -type f -name 'aura-*.sql.age' -mtime "+${retention_days}" -delete
find "$AURA_BACKUP_DIR" -maxdepth 1 -type f -name 'aura-*.sql.age.sha256' -mtime "+${retention_days}" -delete

printf 'backup_created=%s\n' "$(basename "$output")"
