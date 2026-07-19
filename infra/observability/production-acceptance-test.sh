#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE_FILE="${ROOT}/infra/compose/docker-compose.prod.yml"
ENV_FILE="${AURA_COMPOSE_ENV_FILE:-${ROOT}/infra/compose/.env.test}"
PROJECT="aura-u028-${RANDOM}-${RANDOM}"
export COMPOSE_PROJECT_NAME="$PROJECT"
COMPOSE_FILES=(-f "$COMPOSE_FILE")
if [[ -n "${AURA_COMPOSE_EXTRA_FILE:-}" ]]; then
  COMPOSE_FILES+=(-f "$AURA_COMPOSE_EXTRA_FILE")
fi

if docker compose version >/dev/null 2>&1; then
  COMPOSE=(docker compose)
elif command -v docker-compose >/dev/null 2>&1; then
  COMPOSE=(docker-compose)
else
  printf '%s\n' "docker compose or docker-compose is required" >&2
  exit 64
fi

compose() {
  "${COMPOSE[@]}" --env-file "$ENV_FILE" "${COMPOSE_FILES[@]}" "$@"
}

cleanup() {
  status=$?
  compose down -v --remove-orphans >/dev/null 2>&1 || true
  exit "$status"
}
trap cleanup EXIT INT TERM

compose down -v --remove-orphans >/dev/null 2>&1 || true
compose up -d --build --wait

base_url="${AURA_ACCEPTANCE_BASE_URL:-http://127.0.0.1:${AURA_HTTP_PORT:-18080}}"
curl --fail --silent --show-error "${base_url}/healthz" >/dev/null
curl --fail --silent --show-error "${base_url}/readyz" >/dev/null
if curl --fail --silent --show-error "${base_url}/metrics" >/dev/null; then
  printf '%s\n' "metrics must not be public through Caddy" >&2
  exit 1
fi

compose exec -T postgres \
  pg_isready -U "${POSTGRES_USER:-aura}" -d "${POSTGRES_DB:-aura}" >/dev/null

printf 'compose_project=%s\n' "$PROJECT"
printf 'compose_clean_boot=1\n'
printf 'health_ready_metrics_boundary=1\n'
printf 'backup_restore=deferred_external\n'
printf 'audit_log_retention=deferred_database_fixture\n'
printf 'webhook_notification=blocked_external\n'
"${ROOT}/infra/observability/fault-injection-test.sh"
