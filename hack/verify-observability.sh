#!/usr/bin/env bash
# logs link + Loki + Tekton .
set -euo pipefail

API_BASE="${API_BASE:-http://127.0.0.1:8080}"
PROJECT="${PROJECT:-myteam}"
APP="${APP:-hello-http}"
START_SERVER="${START_SERVER:-1}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="${ROOT}/bin/sap"
API_BIN="${ROOT}/bin/sap-api-server"
SERVER_PID=""

cleanup() {
  if [[ -n "${SERVER_PID}" ]] && kill -0 "${SERVER_PID}" 2>/dev/null; then
    kill "${SERVER_PID}" 2>/dev/null || true
    wait "${SERVER_PID}" 2>/dev/null || true
  fi
}
trap cleanup EXIT

curl_api() {
  curl -sf -H "Authorization: Bearer ${SAP_TOKEN:-dev-token}" "$@"
}

echo "== verify =="

need_server() {
  curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/logs/link" >/dev/null 2>&1
}

if ! need_server; then
  if [[ "${START_SERVER}" == "1" ]]; then
    echo "== start sap-api-server (logs API) =="
    export KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}"
    make -C "${ROOT}" build-api >/dev/null
    LOCAL_PORT=$(python3 -c 'import socket;s=socket.socket();s.bind(("",0));print(s.getsockname()[1]);s.close()')
    API_BASE="http://127.0.0.1:${LOCAL_PORT}"
    export ADDR=":${LOCAL_PORT}"
    "${API_BIN}" &
    SERVER_PID=$!
    for _ in $(seq 1 40); do
      need_server && break
      sleep 0.5
    done
    need_server || { echo "FAIL: api with logs routes not up"; exit 1; }
  else
    echo "FAIL: logs/link unreachable (run: make run-api)"
    exit 1
  fi
fi

echo "== GET logs/link =="
LINK_JSON=$(curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/logs/link")
echo "${LINK_JSON}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
for k in ('logql','grafanaUrl','namespace'):
    assert k in d and d[k], f'missing {k}'
assert 'sap_io_application' in d['logql'] or '${APP}' in d['logql']
print('OK: logs/link', 'tekton=', bool(d.get('tektonUrl')))
"

echo "== GET logs (Loki proxy, may be empty) =="
if curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/logs?tail=20" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert 'lines' in d
print('OK: logs lines=', len(d['lines']))
" 2>/dev/null; then
  :
else
  echo "WARN: Loki proxy failed (OK if gateway unreachable from API host)"
fi

echo "== sap app logs-link =="
make -C "${ROOT}" build-cli >/dev/null
export SAP_API_URL="${API_BASE}"
"${BIN}" app logs-link -p "${PROJECT}" -n "${APP}" -o json | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('grafanaUrl')
print('OK: CLI logs-link')
"

echo "== LogQL contains sap_io_application =="
echo "${LINK_JSON}" | python3 -c "
import json,sys
q=json.load(sys.stdin)['logql']
assert 'sap_io_application' in q
print('OK: sap_io_application filter in LogQL')
"

echo ""
echo "== 浏览器验收 =="
echo "1. 应用详情 → 查看日志 → Grafana 外链可开"
echo "2. 构建失败 → 构建列表 Tekton 链接"
echo "3. Alloy 更新后: helm upgrade alloy -f manifests/lgtm/helm-values-alloy.yaml"
echo ""
echo "verify done"
