#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_BIN="${GO_BIN:-$(command -v go || printf '%s' /usr/local/go/bin/go)}"
cleanup() {
  :
}
trap cleanup EXIT INT TERM

cd "${ROOT}/backend"
"${GO_BIN}" test ./tests/integration -count=1
