#!/usr/bin/env bash
set -euo pipefail

cleanup() {
  :
}
trap cleanup EXIT INT TERM

if [[ "${AURA_RUN_EXTERNAL_FAULTS:-0}" != "1" ]]; then
  printf 'fault_injection_status=blocked_external\n'
  printf 'blocked=Stripe webhook, provider alert receiver, and backup target credentials are not configured\n'
  exit 0
fi

: "${AURA_ALERT_WEBHOOK_URL:?AURA_ALERT_WEBHOOK_URL is required}"
: "${AURA_COMPOSE_PROJECT_NAME:?AURA_COMPOSE_PROJECT_NAME is required}"

printf '%s\n' "external fault injection requires the production acceptance harness" >&2
exit 64
