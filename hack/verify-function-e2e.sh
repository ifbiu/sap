#!/usr/bin/env bash
# Function Compute end-to-end smoke.
set -euo pipefail

API_BASE="${API_BASE:-http://console.candide.local}"
PROJECT="${PROJECT:-myteam}"
TOKEN="${SAP_TOKEN:-${TOKEN:-dev-token}}"
KUBECTL="${KUBECTL:-kubectl}"
RUN_ID="${RUN_ID:-$(date +%s)}"
WAIT_TIMEOUT="${WAIT_TIMEOUT:-900}"
CHECK_HTTP_URL="${CHECK_HTTP_URL:-1}"
CHECK_CLUSTER="${CHECK_CLUSTER:-1}"
PY_HTTP="step310-py-http-${RUN_ID}"
GO_HTTP="step310-go-http-${RUN_ID}"
WORKER="step310-worker-${RUN_ID}"
WORKER_SCHEDULE="step310-worker-once-${RUN_ID}"
NS="sap-${PROJECT}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

curl_api() {
  curl -sS --fail-with-body -H "Authorization: Bearer ${TOKEN}" "$@"
}

json_get() {
  python3 -c "import json,sys; d=json.load(sys.stdin); print(d${1})"
}

create_generate_save_publish() {
  local name="$1"
  local language="$2"
  local runtime="$3"
  local description="$4"

  echo "== create ${language}/${runtime} function ${name} =="
  curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/functions/drafts" \
    -H "Content-Type: application/json" \
    -d "{\"name\":\"${name}\",\"language\":\"${language}\",\"runtime\":\"${runtime}\"}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d['name']=='${name}', d
assert d['language']=='${language}', d
assert d['runtime']=='${runtime}', d
print('OK: draft', d['name'])
"

  curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/functions/${name}/generate" \
    -H "Content-Type: application/json" \
    -d "{\"description\":\"${description}\",\"overwrite\":true}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
paths=[f['path'] for f in d['files']]
assert paths, d
assert 'Dockerfile' in paths, paths
print('OK: generated', ','.join(paths[:4]))
"

  curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/functions/${name}/save" \
    -H "Content-Type: application/json" \
    -d "{\"message\":\"SAP save ${name}\"}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('snapshotSHA'), d
print('OK: saved', d.get('commitSHA') or d.get('snapshotSHA'))
"

  curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/functions/${name}/publish" \
    -H "Content-Type: application/json" \
    -d "{\"runtime\":\"${runtime}\",\"message\":\"SAP publish ${name}\"}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d['function']=='${name}', d
assert d['build']['name'], d
print('OK: publish accepted', d['build']['name'])
"
}

wait_function_active() {
  local name="$1"
  local deadline=$((SECONDS + WAIT_TIMEOUT))
  while (( SECONDS < deadline )); do
    local body phase image latest
    body=$(curl_api "${API_BASE}/api/v1/projects/${PROJECT}/functions/${name}")
    phase=$(echo "${body}" | json_get "['phase']")
    image=$(echo "${body}" | python3 -c "import json,sys; print(json.load(sys.stdin).get('image',''))")
    latest=$(echo "${body}" | python3 -c "import json,sys; print(json.load(sys.stdin).get('latestBuild',''))")
    echo "  ${name}: phase=${phase} build=${latest}" >&2
    if [[ "${phase}" == "Active" && -n "${image}" ]]; then
      echo "${body}"
      return 0
    fi
    if [[ "${phase}" == "Failed" ]]; then
      echo "${body}" >&2
      return 1
    fi
    sleep 15
  done
  echo "FAIL: timeout waiting for ${name} Active" >&2
  return 1
}

verify_build_and_logs() {
  local name="$1"
  local expect_selector="$2"
  curl_api "${API_BASE}/api/v1/projects/${PROJECT}/functions/${name}/builds" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d and d[0].get('phase')=='Succeeded', d
assert d[0].get('pipelineRun'), d
print('OK: build succeeded', d[0]['name'])
"
  curl_api "${API_BASE}/api/v1/projects/${PROJECT}/functions/${name}/logs/link" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert '${expect_selector}' in d['logql'], d
assert d.get('grafanaUrl'), d
assert d.get('tektonUrl'), d
print('OK: logs link', d['logql'])
"
}

verify_http_url() {
  local body="$1"
  local url
  url=$(echo "${body}" | python3 -c "import json,sys; print(json.load(sys.stdin).get('url',''))")
  if [[ -z "${url}" ]]; then
    echo "FAIL: function URL is empty"
    return 1
  fi
  echo "  URL=${url}"
  if [[ "${CHECK_HTTP_URL}" == "1" ]]; then
		curl_function_url "${url}"
    echo "OK: URL returns HTTP 2xx"
  fi
}

curl_function_url() {
	local url="$1"
	if curl -sf --connect-timeout 10 "${url}" >/dev/null; then
		return 0
	fi
	local host
	host=$(python3 -c 'import sys, urllib.parse; print(urllib.parse.urlparse(sys.argv[1]).hostname or "")' "${url}")
	if [[ -z "${host}" ]] || ! command -v "${KUBECTL}" >/dev/null 2>&1; then
		return 1
	fi
	local ingress_ip
	ingress_ip=$("${KUBECTL}" get svc -n istio-system istio-ingressgateway -o jsonpath='{.status.loadBalancer.ingress[0].ip}' 2>/dev/null || true)
	if [[ -z "${ingress_ip}" ]]; then
		ingress_ip=$("${KUBECTL}" get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}' 2>/dev/null || true)
	fi
	if [[ -z "${ingress_ip}" ]]; then
		return 1
	fi
	curl -sf --connect-timeout 10 --resolve "${host}:80:${ingress_ip}" "${url}" >/dev/null
}

create_once_schedule() {
  local run_at
  run_at=$(python3 -c 'import datetime; print((datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(seconds=30)).replace(microsecond=0).isoformat().replace("+00:00","Z"))')
  curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/functions/${WORKER}/schedules" \
    -H "Content-Type: application/json" \
    -d "{\"name\":\"${WORKER_SCHEDULE}\",\"triggerType\":\"Once\",\"runAt\":\"${run_at}\",\"timezone\":\"UTC\"}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d['name']=='${WORKER_SCHEDULE}', d
assert d['functionRef']=='${WORKER}', d
print('OK: once schedule created', d['runAt'])
"
}

wait_once_job() {
  if [[ "${CHECK_CLUSTER}" != "1" ]]; then
    echo "SKIP: cluster Job wait disabled"
    return 0
  fi
  local deadline=$((SECONDS + 180))
  while (( SECONDS < deadline )); do
    local job
    job=$("${KUBECTL}" -n "${NS}" get jobs -l "sap.io/schedule=${WORKER_SCHEDULE}" -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
    if [[ -n "${job}" ]]; then
      echo "  job=${job}"
      "${KUBECTL}" -n "${NS}" wait --for=condition=complete "job/${job}" --timeout=180s
      "${KUBECTL}" -n "${NS}" get "job/${job}" -o jsonpath='{.spec.template.spec.automountServiceAccountToken}{" "}{.spec.template.spec.containers[0].securityContext.privileged}{"\n"}'
      return 0
    fi
    sleep 5
  done
  echo "FAIL: timeout waiting for schedule job"
  return 1
}

echo "== Function E2E verify =="
echo "API_BASE=${API_BASE} PROJECT=${PROJECT} RUN_ID=${RUN_ID}"

(cd "${ROOT}/web" && npm run build >/dev/null)
echo "OK: console build"

create_generate_save_publish "${PY_HTTP}" "python" "http" "SAP Python HTTP smoke"
PY_BODY=$(wait_function_active "${PY_HTTP}")
verify_http_url "${PY_BODY}"
verify_build_and_logs "${PY_HTTP}" "sap_io_application"

create_generate_save_publish "${GO_HTTP}" "golang" "http" "SAP Golang HTTP smoke"
GO_BODY=$(wait_function_active "${GO_HTTP}")
verify_http_url "${GO_BODY}"
verify_build_and_logs "${GO_HTTP}" "sap_io_application"

create_generate_save_publish "${WORKER}" "python" "worker" "SAP Worker smoke"
wait_function_active "${WORKER}" >/dev/null
verify_build_and_logs "${WORKER}" "sap_io_function"
create_once_schedule
wait_once_job

curl_api "${API_BASE}/api/v1/projects/${PROJECT}/schedules/${WORKER_SCHEDULE}/logs/link" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert 'sap_io_schedule' in d['logql'], d
assert d.get('grafanaUrl'), d
print('OK: schedule logs link', d['logql'])
"

echo "OK: Function E2E smoke done"
echo "Created resources:"
echo "  Python HTTP: ${PY_HTTP}"
echo "  Golang HTTP: ${GO_HTTP}"
echo "  Worker:      ${WORKER}"
echo "  Schedule:    ${WORKER_SCHEDULE}"
