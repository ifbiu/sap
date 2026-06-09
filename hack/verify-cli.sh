#!/usr/bin/env bash
# sap CLI — sap app deploy = POST .../builds
set -euo pipefail

API_BASE="${API_BASE:-http://127.0.0.1:8080}"
PROJECT="${PROJECT:-myteam}"
APP="${APP:-hello-http}"
START_SERVER="${START_SERVER:-0}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="${ROOT}/bin/sap"
SERVER_PID=""

cleanup() {
  if [[ -n "${SERVER_PID}" ]] && kill -0 "${SERVER_PID}" 2>/dev/null; then
    kill "${SERVER_PID}" 2>/dev/null || true
    wait "${SERVER_PID}" 2>/dev/null || true
  fi
}
trap cleanup EXIT

if ! curl -sf "${API_BASE}/health" >/dev/null 2>&1; then
  if [[ "${START_SERVER}" == "1" ]]; then
    echo "== start sap-api-server =="
    export KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}"
    make -C "${ROOT}" build-api >/dev/null
    "${ROOT}/bin/sap-api-server" &
    SERVER_PID=$!
    for _ in $(seq 1 30); do
      curl -sf "${API_BASE}/health" >/dev/null 2>&1 && break
      sleep 1
    done
  else
    echo "FAIL: ${API_BASE}/health unreachable"
    exit 1
  fi
fi

echo "== sap app deploy (CLI) =="
export SAP_API_URL="${API_BASE}"
export SAP_TOKEN="${SAP_TOKEN:-dev-token}"
OUT=$("${BIN}" app deploy -p "${PROJECT}" -n "${APP}" -o json)
CLI_BUILD=$(echo "${OUT}" | python3 -c "import json,sys; print(json.load(sys.stdin)['name'])")
echo "CLI created build=${CLI_BUILD}"

echo "== curl POST build (reference) =="
REF_JSON=$(curl -sf -X POST \
  -H "Authorization: Bearer ${SAP_TOKEN}" \
  -H "Content-Type: application/json" \
  "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/builds" \
  -d '{"gitRevision":"main"}')
REF_BUILD=$(echo "${REF_JSON}" | python3 -c "import json,sys; print(json.load(sys.stdin)['name'])")
echo "curl created build=${REF_BUILD}"

echo "== sap app builds list =="
"${BIN}" app builds -p "${PROJECT}" -n "${APP}" -o json | python3 -c "
import json,sys
names=[b['name'] for b in json.load(sys.stdin)]
assert '${CLI_BUILD}' in names, names[:5]
print('OK: CLI build in list')
"

echo "== sap app get =="
"${BIN}" app get -p "${PROJECT}" -n "${APP}" -o json | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('name')=='${APP}'
print('OK: app get')
"

echo ""
echo "verify done"
