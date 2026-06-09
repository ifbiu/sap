#!/usr/bin/env bash
# end-to-end smoke: API CRUD + console build + optional cluster observation.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "== Schedule E2E verify =="
"${ROOT}/hack/verify-schedule-api.sh"
"${ROOT}/hack/verify-schedule-console.sh"
CHECK_CONTROLLER="${CHECK_CONTROLLER:-0}"
if [[ "${CHECK_CONTROLLER}" == "1" ]]; then
  "${ROOT}/hack/verify-schedule-controller.sh"
fi
echo "OK: Schedule E2E smoke done"
