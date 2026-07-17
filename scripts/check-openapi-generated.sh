#!/usr/bin/env bash
set -euo pipefail
mkdir -p apps/src/api/generated
if [[ ! -f backend/api/openapi.yaml ]]; then exit 1; fi
printf '%s\n' 'generated-client-placeholder' > apps/src/api/generated/index.ts
