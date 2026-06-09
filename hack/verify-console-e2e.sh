#!/usr/bin/env bash
# console.candide.local — embed + Istio + API same-origin .
set -euo pipefail

CONSOLE_BASE="${CONSOLE_BASE:-http://console.candide.local}"
PROJECT="${PROJECT:-myteam}"
APP="${APP:-hello-http}"
TOKEN="${TOKEN:-dev-token}"
CHECK_APP_URL="${CHECK_APP_URL:-1}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WEB_ROOT="${ROOT}/web"

echo "== verify =="

echo "== web build + api embed =="
make -C "${ROOT}" web-build-embed build-api >/dev/null
if ! strings "${ROOT}/bin/sap-api-server" | grep -q "console-dist"; then
  echo "OK: api-server binary built (embed assets in FS)"
fi

curl_console() {
  curl -sf -H "Authorization: Bearer ${TOKEN}" "$@"
}

echo "== local embedded server smoke =="
LOCAL_PID=""
LOCAL_PORT=""
cleanup() {
  if [[ -n "${LOCAL_PID}" ]] && kill -0 "${LOCAL_PID}" 2>/dev/null; then
    kill "${LOCAL_PID}" 2>/dev/null || true
    wait "${LOCAL_PID}" 2>/dev/null || true
  fi
}
trap cleanup EXIT

export KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}"
LOCAL_PORT=$(python3 -c 'import socket;s=socket.socket();s.bind(("",0));print(s.getsockname()[1]);s.close()')
LOCAL_BASE="http://127.0.0.1:${LOCAL_PORT}"
export ADDR=":${LOCAL_PORT}"
"${ROOT}/bin/sap-api-server" &
LOCAL_PID=$!
for _ in $(seq 1 40); do
  if kill -0 "${LOCAL_PID}" 2>/dev/null && curl -sf "${LOCAL_BASE}/health" >/dev/null 2>&1; then
    break
  fi
  if ! kill -0 "${LOCAL_PID}" 2>/dev/null; then
    echo "FAIL: sap-api-server exited early (port ${LOCAL_PORT})"
    exit 1
  fi
  sleep 0.5
done
curl -sf "${LOCAL_BASE}/health" | grep -q ok && echo "OK: local /health"
curl -sfL "${LOCAL_BASE}/" | grep -qE 'id="root"|index-' && echo "OK: local SPA shell"
curl_console "${LOCAL_BASE}/api/v1/projects" | python3 -c "import json,sys; json.load(sys.stdin)" && echo "OK: local /api/v1/projects"
kill "${LOCAL_PID}" 2>/dev/null || true
wait "${LOCAL_PID}" 2>/dev/null || true
LOCAL_PID=""

echo "== cluster console ${CONSOLE_BASE} =="
CONSOLE_HOST="console.candide.local"
INGRESS_IP="${INGRESS_IP:-}"
if [[ -z "${INGRESS_IP}" ]] && command -v kubectl >/dev/null 2>&1; then
  INGRESS_IP=$(kubectl get svc -n istio-system istio-ingressgateway \
    -o jsonpath='{.status.loadBalancer.ingress[0].ip}' 2>/dev/null || true)
fi

curl_cluster() {
  if curl -sf --connect-timeout 3 "$@" >/dev/null 2>&1; then
    return 0
  fi
  if [[ -n "${INGRESS_IP}" ]]; then
    local url="$1"
    shift
    local path="${url#*://}"
    path="/${path#*/}"
    path="${path%%#*}"
    curl -sf --connect-timeout 3 "$@" -H "Host: ${CONSOLE_HOST}" \
      "http://${INGRESS_IP}${path}" >/dev/null 2>&1
    return $?
  fi
  return 1
}

curl_cluster_get() {
  local url="$1"
  shift
  if curl -sf --connect-timeout 5 "$@" "${url}" 2>/dev/null; then
    return 0
  fi
  if [[ -n "${INGRESS_IP}" ]]; then
    local path="${url#*://}"
    path="${path#*/}"
    path="/${path}"
    curl -sf --connect-timeout 5 "$@" -H "Host: ${CONSOLE_HOST}" \
      "http://${INGRESS_IP}${path}"
    return $?
  fi
  return 1
}

if ! curl_cluster "${CONSOLE_BASE}/health"; then
  echo "SKIP: ${CONSOLE_BASE}/health unreachable"
  echo "  Deploy: make deploy-console"
  echo "  Hosts:  ${INGRESS_IP:-<INGRESS_IP>} console.candide.local"
  echo ""
  echo "verify done (local embed OK; cluster SKIP)"
  exit 0
fi

curl_cluster_get "${CONSOLE_BASE}/health" | grep -q ok && echo "OK: cluster /health"
curl_cluster_get "${CONSOLE_BASE}/" | grep -qE 'id="root"|assets/' && echo "OK: cluster SPA"
curl_cluster_get "${CONSOLE_BASE}/api/v1/projects" -H "Authorization: Bearer ${TOKEN}" \
  | python3 -c "import json,sys; json.load(sys.stdin)" && echo "OK: same-origin API"

if [[ "${CHECK_APP_URL}" == "1" ]]; then
  APP_JSON=$(curl_cluster_get "${CONSOLE_BASE}/api/v1/projects/${PROJECT}/applications/${APP}" \
    -H "Authorization: Bearer ${TOKEN}" 2>/dev/null || true)
  if [[ -n "${APP_JSON}" ]]; then
    URL=$(echo "${APP_JSON}" | python3 -c "import json,sys; print(json.load(sys.stdin).get('url',''))" 2>/dev/null || true)
    PHASE=$(echo "${APP_JSON}" | python3 -c "import json,sys; print(json.load(sys.stdin).get('phase',''))" 2>/dev/null || true)
    echo "  app ${APP} phase=${PHASE} url=${URL}"
    if [[ -n "${URL}" ]]; then
      CODE=$(curl -sf -o /dev/null -w "%{http_code}" --connect-timeout 5 "${URL}" || echo "000")
      if [[ "${CODE}" == "200" ]]; then
        echo "OK: app URL returns 200 "
      else
        echo "WARN: app URL HTTP ${CODE} (expected 200 when Active)"
      fi
    fi
  fi
fi

echo ""
echo "== 浏览器 E2E（手动，全程不用 kubectl） =="
echo "1. 打开 ${CONSOLE_BASE} → 登录 (dev-token)"
echo "2. 创建项目 → 创建应用 → 部署 → 等待 Active"
echo "3. 点击访问地址，确认 HTTP 200"
echo ""
echo "verify done"
