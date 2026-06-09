#!/usr/bin/env bash
# deploy button + builds list .
set -euo pipefail

API_BASE="${API_BASE:-http://127.0.0.1:8080}"
PROJECT="${PROJECT:-myteam}"
APP="${APP:-hello-http}"
WEB_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../web" && pwd)"
KUBECTL="${KUBECTL:-kubectl}"
CHECK_CR="${CHECK_CR:-1}"
WAIT_PHASE="${WAIT_PHASE:-0}"
PHASE_TIMEOUT="${PHASE_TIMEOUT:-120}"

echo "== verify =="

echo "== web build =="
(cd "${WEB_ROOT}" && npm run build)
echo "OK: tsc + vite build"

curl_api() {
  curl -sf -H "Authorization: Bearer dev-token" "$@"
}

echo "== GET application ${APP} =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('name')=='${APP}'
print('OK: application exists')
"

echo "== POST build (deploy) =="
BUILD_JSON=$(curl_api -X POST \
  "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/builds" \
  -H "Content-Type: application/json" \
  -d '{"gitRevision":"main"}')
BUILD_NAME=$(echo "${BUILD_JSON}" | python3 -c "import json,sys; print(json.load(sys.stdin)['name'])")
echo "${BUILD_JSON}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('application')=='${APP}'
print('OK: create build', d.get('name'), 'phase=', d.get('phase',''))
"

echo "== GET builds list contains ${BUILD_NAME} =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/builds" | python3 -c "
import json,sys
names=[b['name'] for b in json.load(sys.stdin)]
assert '${BUILD_NAME}' in names, names[:5]
print('OK: build in list')
"

echo "== GET build ${BUILD_NAME} =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/builds/${BUILD_NAME}" \
  | grep -q "${BUILD_NAME}" && echo "OK: get build"

if [[ "${CHECK_CR}" == "1" ]] && command -v "${KUBECTL}" >/dev/null 2>&1; then
  if "${KUBECTL}" cluster-info >/dev/null 2>&1; then
    NS="sap-${PROJECT}"
    "${KUBECTL}" get builds.sap.ifbiu.com "${BUILD_NAME}" -n "${NS}" -o name \
      | grep -q "${BUILD_NAME}" && echo "OK: Build CR ${BUILD_NAME}"
  fi
fi

if [[ "${WAIT_PHASE}" == "1" ]]; then
  echo "== poll application phase (up to ${PHASE_TIMEOUT}s) =="
  end=$((SECONDS + PHASE_TIMEOUT))
  while (( SECONDS < end )); do
    PHASE=$(curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}" \
      | python3 -c "import json,sys; print(json.load(sys.stdin).get('phase',''))")
    echo "  phase=${PHASE}"
    if [[ "${PHASE}" == "Active" || "${PHASE}" == "Failed" ]]; then
      echo "OK: terminal phase ${PHASE}"
      break
    fi
    sleep 5
  done
fi

echo ""
echo "== 浏览器验收（手动） =="
echo "1. 应用详情 → 点击「部署」→ 跳转构建列表且出现新记录"
echo "2. 构建列表 / 详情轮询至 Active 或 Failed"
echo "3. Failed 时见红色提示与「构建记录」入口"
echo ""
echo "verify done (build=${BUILD_NAME})"
