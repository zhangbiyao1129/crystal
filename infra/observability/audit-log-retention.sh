#!/usr/bin/env bash
set -euo pipefail

: "${DATABASE_URL:?DATABASE_URL is required}"
command -v psql >/dev/null || {
  printf '%s\n' "psql is required" >&2
  exit 64
}

cleanup() {
  :
}
trap cleanup EXIT INT TERM

deleted="$(
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -Atqc \
    "WITH removed AS (
       DELETE FROM audit_logs
       WHERE created_at < now() - interval '90 days'
       RETURNING id
     )
     SELECT count(*) FROM removed"
)"
printf 'audit_logs_deleted=%s\n' "$deleted"
