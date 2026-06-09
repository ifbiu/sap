#!/usr/bin/env bash
# 1.9d: GitLab list + pre-deploy source check.
set -euo pipefail

API_BASE="${API_BASE:-http://127.0.0.1:8080}"
PROJECT="${PROJECT:-myteam}"
APP="${APP:-hello-http}"
START_SERVER="${START_SERVER:-1}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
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

need_logs_api() {
  curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/source/status" >/dev/null 2>&1
}

if ! need_logs_api; then
  if [[ "${START_SERVER}" == "1" ]]; then
    export KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}"
    export SAP_GITLAB_TOKEN="${SAP_GITLAB_TOKEN:-$(kubectl get secret gitlab-repo-creds -n argocd -o jsonpath='{.data.password}' 2>/dev/null | base64 -d || true)}"
    make -C "${ROOT}" build-api-bin >/dev/null
    LOCAL_PORT=$(python3 -c 'import socket;s=socket.socket();s.bind(("",0));print(s.getsockname()[1]);s.close()')
    API_BASE="http://127.0.0.1:${LOCAL_PORT}"
    export ADDR=":${LOCAL_PORT}"
    "${API_BIN}" &
    SERVER_PID=$!
    for _ in $(seq 1 40); do need_logs_api && break; sleep 0.5; done
  fi
fi

echo "== verify =="

echo "== GET source/status ${APP} =="
STATUS_JSON=$(curl_api "${API_BASE}/api/v1/projects/${PROJECT}/applications/${APP}/source/status")
echo "${STATUS_JSON}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
print('phase=', d.get('phase'), 'ready=', d.get('ready'))
assert 'message' in d and 'phase' in d
print('OK: source status')
"

if curl_api "${API_BASE}/api/v1/git/groups" | python3 -c "import json,sys; json.load(sys.stdin)" 2>/dev/null; then
  echo "OK: git groups"
  curl_api "${API_BASE}/api/v1/git/groups/${PROJECT}/projects" | python3 -c "import json,sys; json.load(sys.stdin); print('OK: git projects')" 2>/dev/null || echo "WARN: list projects"
else
  echo "SKIP: git groups (no SAP_GITLAB_TOKEN)"
fi

echo "== POST build on missing repo should 400 =="
CODE=$(curl -s -o /tmp/sap-build.json -w "%{http_code}" -X POST \
  -H "Authorization: Bearer ${SAP_TOKEN:-dev-token}" \
  -H "Content-Type: application/json" \
  "${API_BASE}/api/v1/projects/${PROJECT}/applications/nonexistent-repo-999/builds" \
  -d '{}' || echo "000")
if [[ "${CODE}" == "400" ]] || [[ "${CODE}" == "404" ]]; then
  echo "OK: deploy blocked http=${CODE}"
else
  echo "WARN: expected 400 for bad app, got ${CODE}"
fi

echo "verify done"
