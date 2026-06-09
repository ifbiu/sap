#!/usr/bin/env bash
# sap-api-server REST ↔ SAP CRDs .
set -euo pipefail

API_BASE="${API_BASE:-http://127.0.0.1:8080}"
PROJECT="${PROJECT:-myteam}"
APP="${APP:-hello-http}"
START_SERVER="${START_SERVER:-0}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="${ROOT}/bin/sap-api-server"
SERVER_PID=""

cleanup() {
  if [[ -n "${SERVER_PID}" ]] && kill -0 "${SERVER_PID}" 2>/dev/null; then
    kill "${SERVER_PID}" 2>/dev/null || true
    wait "${SERVER_PID}" 2>/dev/null || true
  fi
}
trap cleanup EXIT

curl_api() {
  curl -sf "$@"
}

wait_health() {
  local i
  for i in $(seq 1 30); do
    if curl_api "${API_BASE}/health" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

if ! curl_api "${API_BASE}/health" >/dev/null 2>&1; then
  if [[ "${START_SERVER}" == "1" ]]; then
    echo "== start sap-api-server =="
    export KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}"
    make -C "${ROOT}" build-api >/dev/null
    "${BIN}" &
    SERVER_PID=$!
    wait_health || { echo "FAIL: api server not up"; exit 1; }
  else
    echo "FAIL: ${API_BASE}/health unreachable (run: make run-api  or  START_SERVER=1 make verify-api)"
    exit 1
  fi
fi

echo "== GET /health =="
curl_api "${API_BASE}/health" | grep -q ok && echo "OK: health"

echo "== GET /projects =="
curl_api "${API_BASE}/api/v1/projects" | python3 -c "import json,sys; json.load(sys.stdin)" && echo "OK: projects list"

echo "== GET /projects/${PROJECT} =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}" | grep -q "\"name\":\"${PROJECT}\"" && echo "OK: project ${PROJECT}"

echo "== GET application ${APP} (status fields) =="
APP_JSON=$(curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}")
echo "${APP_JSON}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
for k in ('name','project','phase','url','build','ready','synced','image'):
    assert k in d, f'missing {k}'
print('OK: application DTO has build/ready/synced/phase/url')
"

echo "== POST build (Create Build CR only) =="
BUILD_JSON=$(curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/builds" \
  -H 'Content-Type: application/json' -d '{"gitRevision":"main"}')
BUILD_NAME=$(echo "${BUILD_JSON}" | python3 -c "import json,sys; print(json.load(sys.stdin)['name'])")
echo "created build=${BUILD_NAME}"
echo "${BUILD_JSON}" | grep -q '"phase"' && echo "OK: build response"

echo "== GET build ${BUILD_NAME} =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/builds/${BUILD_NAME}" \
  | grep -q "${BUILD_NAME}" && echo "OK: get build"

echo "== GET builds list =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/builds" \
  | python3 -c "import json,sys; assert isinstance(json.load(sys.stdin), list)" && echo "OK: builds list"

echo "== verify done =="
