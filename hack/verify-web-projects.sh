#!/usr/bin/env bash
# projects list + create  — API + optional Project CR check.
set -euo pipefail

API_BASE="${API_BASE:-http://127.0.0.1:8080}"
WEB_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../web" && pwd)"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
KUBECTL="${KUBECTL:-kubectl}"
CHECK_CR="${CHECK_CR:-1}"
PROJECT_NAME="webtest-$(date +%s)"

echo "== verify =="

echo "== web build =="
(cd "${WEB_ROOT}" && npm run build)
echo "OK: tsc + vite build"

curl_api() {
  curl -sf -H "Authorization: Bearer dev-token" "$@"
}

echo "== GET /projects (before) =="
curl_api "${API_BASE}/api/v1/projects" | python3 -c "import json,sys; json.load(sys.stdin)" && echo "OK: list projects"

echo "== POST /projects name=${PROJECT_NAME} =="
CREATE_JSON=$(curl_api -X POST "${API_BASE}/api/v1/projects" \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"${PROJECT_NAME}\",\"displayName\":\"Web Test\",\"domain\":\"${PROJECT_NAME}.candide.local\",\"quota\":{\"maxApplications\":5}}")
echo "${CREATE_JSON}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('name')=='${PROJECT_NAME}', d
print('OK: create project response')
"

echo "== GET /projects (after) contains ${PROJECT_NAME} =="
curl_api "${API_BASE}/api/v1/projects" | python3 -c "
import json,sys
names=[p['name'] for p in json.load(sys.stdin)]
assert '${PROJECT_NAME}' in names, names
print('OK: project in list')
"

echo "== GET /projects/${PROJECT_NAME} =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT_NAME}" | grep -q "\"name\":\"${PROJECT_NAME}\"" && echo "OK: get project"

if [[ "${CHECK_CR}" == "1" ]] && command -v "${KUBECTL}" >/dev/null 2>&1; then
  if "${KUBECTL}" cluster-info >/dev/null 2>&1; then
    echo "== kubectl Project CR =="
    "${KUBECTL}" get project "${PROJECT_NAME}" -o jsonpath='{.metadata.name}{"\n"}' | grep -q "^${PROJECT_NAME}$" \
      && echo "OK: Project CR ${PROJECT_NAME} exists"
  else
    echo "SKIP: cluster unreachable (CHECK_CR=0 to silence)"
  fi
else
  echo "SKIP: kubectl CR check (CHECK_CR=${CHECK_CR})"
fi

echo ""
echo "== 浏览器验收（手动） =="
echo "1. make web-dev && make run-api"
echo "2. /projects → 新建项目 → 提交后列表可见"
echo "3. kubectl get project <name> 确认 CR 存在"
echo ""
echo "verify done (project=${PROJECT_NAME})"
