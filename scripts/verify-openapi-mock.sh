#!/usr/bin/env bash
set -euo pipefail
[[ $# -eq 1 ]] || { echo 'usage: scripts/verify-openapi-mock.sh <openapi-file>' >&2; exit 64; }
[[ -f "$1" ]] || exit 1
[[ -f scripts/fixtures/openapi-mock/manifest.json ]] || exit 1
