#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_BIN="${GO_BIN:-$(command -v go || printf '%s' /usr/local/go/bin/go)}"
cleanup() {
  :
}
trap cleanup EXIT INT TERM

require_source() {
  pattern="$1"
  file="$2"
  grep -Fq "$pattern" "${ROOT}/${file}" || {
    printf 'authorization guard missing: %s in %s\n' "$pattern" "$file" >&2
    exit 1
  }
}

require_source 'protectedMiddleware = auth.Middleware' backend/cmd/api/main.go
require_source 'auth.RequireRole("admin")' backend/cmd/api/main.go
require_source 'admin role required' backend/internal/admin/http.go
require_source 'admin role required' backend/internal/admin/shipping_http.go
require_source 'admin role required' backend/internal/order/status_http.go
require_source 'admin role required' backend/internal/payment/http.go
require_source 'user.Role == "operator" || user.Role == "admin"' backend/internal/notification/http.go

cd "${ROOT}/backend"
"${GO_BIN}" test ./internal/auth ./internal/admin ./internal/catalog ./internal/order ./internal/payment ./internal/fulfillment ./internal/notification \
  -run 'Test(MissingBearerToken|AdminRoleRequired|RoleChangeRequiresAdmin|AuditLogReadRequiresAdminAndOmitsSnapshots|ShippingRateReplacementRequiresAdmin|AdminStoneCreateRequiresAdmin|AdminOrderTransitionAllowsProductionAndDelivery|AdminOrderTransitionRejectsIllegalStates|RefundRequiresAdmin|ShipmentOwnership|PushTokenOwnership|UploadConstraints)$' \
  -count=1

printf 'Authorization audit passed\n'
