#!/usr/bin/env bash
# applications list / create / detail status .
set -euo pipefail

API_BASE="${API_BASE:-http://127.0.0.1:8080}"
PROJECT="${PROJECT:-myteam}"
WEB_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../web" && pwd)"
KUBECTL="${KUBECTL:-kubectl}"
CHECK_CR="${CHECK_CR:-1}"
APP_NAME="webapp-$(date +%s)"

echo "== verify =="

echo "== web build =="
(cd "${WEB_ROOT}" && npm run build)
echo "OK: tsc + vite build"

curl_api() {
  curl -sf -H "Authorization: Bearer dev-token" "$@"
}

echo "== POST application ${APP_NAME} in ${PROJECT} =="
CREATE_JSON=$(curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/applications" \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"${APP_NAME}\",\"source\":{\"gitUrl\":\"https://gitlab.candide.local/${PROJECT}/${APP_NAME}.git\",\"branch\":\"main\"},\"route\":{\"hosts\":[\"${APP_NAME}.${PROJECT}.candide.local\"]},\"scaling\":{\"minScale\":0,\"maxScale\":5}}")
echo "${CREATE_JSON}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('name')=='${APP_NAME}', d
for k in ('ready','synced'):
    assert k in d, f'missing {k}'
print('OK: create application')
"

echo "== GET applications list contains ${APP_NAME} =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications" | python3 -c "
import json,sys
names=[a['name'] for a in json.load(sys.stdin)]
assert '${APP_NAME}' in names, names
print('OK: app in list')
"

echo "== GET application detail (status fields) =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP_NAME}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
for k in ('name','project','ready','synced'):
    assert k in d, f'missing {k}'
# phase/url/build may be omitted (json omitempty) until controller reconciles
for opt in ('phase','url','build'):
    if opt in d:
        print(f'  {opt}={d[opt]!r}')
print('OK: detail DTO has ready/synced (+ optional phase/url/build)')
"

if [[ "${CHECK_CR}" == "1" ]] && command -v "${KUBECTL}" >/dev/null 2>&1; then
  if "${KUBECTL}" cluster-info >/dev/null 2>&1; then
    echo "== kubectl Application CR =="
    NS="sap-${PROJECT}"
    "${KUBECTL}" get applications.sap.ifbiu.com "${APP_NAME}" -n "${NS}" \
      -o jsonpath='{.metadata.name}{"\n"}' \
      | grep -q "^${APP_NAME}$" && echo "OK: Application CR in ${NS}"
  else
    echo "SKIP: cluster unreachable"
  fi
fi

echo ""
echo "== 浏览器验收（手动） =="
echo "1. /projects/myteam/apps → 表格列：名称、阶段、URL"
echo "2. 新建应用 → 填写 gitUrl/branch/host/min/max → 列表可见"
echo "3. 进入详情 → 四项状态徽章，约 5s 自动刷新"
echo ""
echo "verify done (app=${APP_NAME})"
