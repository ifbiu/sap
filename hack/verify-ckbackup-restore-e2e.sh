#!/usr/bin/env bash
# ckbackup restore end-to-end — POST /api/restore → Workflow → completed + row validation.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT="${PROJECT:-bill}"
NS="sap-${PROJECT}"
APP="${APP:-ckbackup}"
KUBECTL="${KUBCTL:-kubectl}"
CKBACKUP_URL="${CKBACKUP_URL:-http://${APP}-00003.${NS}.svc.cluster.local}"
CKBACKUP_GATEWAY_URL="${CKBACKUP_GATEWAY_URL:-http://${APP}.${NS}.svc.cluster.local}"
SAP_API_URL="${SAP_API_URL:-http://sap-api-server.sap-system.svc.cluster.local:8080}"
SAP_TOKEN="${SAP_TOKEN:-${TOKEN:-dev-token}}"
CKBACKUP_EXEC_POD="${CKBACKUP_EXEC_POD:-}"
TABLE_NAME="${TABLE_NAME:-multi_cloud_monthly_bill_games}"
BACKUP_VERSION="${BACKUP_VERSION:-}"
SHARDING_KEY="${SHARDING_KEY:-}"
WAIT_TIMEOUT="${WAIT_TIMEOUT:-3600}"
SCALE_ZERO_TIMEOUT="${SCALE_ZERO_TIMEOUT:-600}"
RUN_ID="${RUN_ID:-$(date +%s)}"
CHECK_CLUSTER="${CHECK_CLUSTER:-1}"
SKIP_RESTORE_SUBMIT="${SKIP_RESTORE_SUBMIT:-0}"

json_get() {
  python3 -c "import json,sys; d=json.load(sys.stdin); print(d${1})"
}

curl_ckbackup() {
  if [[ -n "${CKBACKUP_EXEC_POD}" ]]; then
    "${KUBECTL}" exec -n "${NS}" "${CKBACKUP_EXEC_POD}" -- curl -sS --fail-with-body "$@"
  else
    curl -sS --fail-with-body "$@"
  fi
}

curl_sap() {
  if [[ -n "${CKBACKUP_EXEC_POD}" ]]; then
    "${KUBECTL}" exec -n "${NS}" "${CKBACKUP_EXEC_POD}" -- \
      curl -sS --fail-with-body -H "Authorization: Bearer ${SAP_TOKEN}" "$@"
  else
    curl -sS --fail-with-body -H "Authorization: Bearer ${SAP_TOKEN}" "$@"
  fi
}

is_api_error_body() {
  python3 -c "import json,sys; d=json.load(sys.stdin); sys.exit(0 if d.get('success') is False else 1)" 2>/dev/null
}

echo "== ckbackup restore E2E =="
echo "project=${PROJECT} ns=${NS} ckbackup=${CKBACKUP_URL}"

if [[ -z "${BACKUP_VERSION}" ]]; then
  echo "FAIL: BACKUP_VERSION is required (a completed backup_version from a completed backup)" >&2
  echo "示例: BACKUP_VERSION=2026-05-27_0001 TABLE_NAME=... $0" >&2
  exit 1
fi

if [[ "${CHECK_CLUSTER}" == "1" ]]; then
  if ! command -v "${KUBECTL}" >/dev/null 2>&1 || ! "${KUBECTL}" cluster-info >/dev/null 2>&1; then
    echo "FAIL: kubectl cluster unreachable (set CHECK_CLUSTER=0 to skip)" >&2
    exit 1
  fi
  if [[ -z "${CKBACKUP_EXEC_POD}" ]] && "${KUBECTL}" get pod ckbackup-e2e-probe -n "${NS}" >/dev/null 2>&1; then
    CKBACKUP_EXEC_POD=ckbackup-e2e-probe
    echo "using CKBACKUP_EXEC_POD=${CKBACKUP_EXEC_POD} for in-cluster HTTP"
  fi
fi

rev=""
if [[ "${CHECK_CLUSTER}" == "1" ]]; then
  "${KUBECTL}" get ksvc "${APP}" -n "${NS}" -o wide || true
  rev=$("${KUBECTL}" get ksvc "${APP}" -n "${NS}" -o jsonpath='{.status.latestReadyRevisionName}' 2>/dev/null || true)
  if [[ -n "${rev}" ]]; then
    actual=$("${KUBECTL}" get revision "${rev}" -n "${NS}" -o jsonpath='{.status.actualReplicas}' 2>/dev/null || echo "?")
    echo "latestReadyRevision=${rev} actualReplicas=${actual}"
  fi
fi

echo "== 1) Wake ckbackup HTTP =="
curl_ckbackup -m 120 "${CKBACKUP_URL}/health" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('status')=='ok', d
print('OK: health', d)
"

echo "== 2) Verify source backup status =="
if ! backup_status=$(curl_ckbackup -m 60 "${CKBACKUP_URL}/api/backup/${BACKUP_VERSION}/status"); then
  echo "FAIL: backup ${BACKUP_VERSION} not found or status API error (need a completed backup from a completed backup)" >&2
  exit 1
fi
if echo "${backup_status}" | is_api_error_body; then
  echo "FAIL: cannot read backup status for ${BACKUP_VERSION}" >&2
  echo "${backup_status}" >&2
  exit 1
fi
echo "${backup_status}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
st=d.get('status')
assert st=='completed', 'backup must be completed before restore, got %r' % st
print('OK: source backup completed', d.get('table_name'), 'shards', d.get('processed_shards'), '/', d.get('total_shards'))
"

if [[ "${SKIP_RESTORE_SUBMIT}" == "1" ]]; then
  echo "SKIP_RESTORE_SUBMIT=1: stopping before /api/restore"
  exit 0
fi

echo "== 3) POST /api/restore =="
restore_payload="{\"table_name\":\"${TABLE_NAME}\",\"backup_version\":\"${BACKUP_VERSION}\""
if [[ -n "${SHARDING_KEY}" ]]; then
  restore_payload+=",\"sharding_key\":\"${SHARDING_KEY}\""
fi
restore_payload+="}"

restore_body=$(curl_ckbackup -m 300 -X POST "${CKBACKUP_URL}/api/restore" \
  -H "Content-Type: application/json" \
  -d "${restore_payload}" || true)

if echo "${restore_body}" | is_api_error_body; then
  echo "FAIL: restore API returned error:" >&2
  echo "${restore_body}" >&2
  echo "" >&2
  echo "常见原因：备份版本不存在、ClickHouse/OSS 不可达、schema 不匹配。" >&2
  exit 2
fi

echo "${restore_body}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
rv=d.get('restore_version') or d.get('task_id')
op=(d.get('operation') or {}).get('name')
assert rv, d
assert op, 'missing operation.name in restore response: %r' % d
print('OK: restore_version=%s operation=%s' % (rv, op))
print(rv)
print(op)
" >"/tmp/ckbackup-restore-e2e-${RUN_ID}.ids"

RESTORE_VERSION=$(sed -n '1p' "/tmp/ckbackup-restore-e2e-${RUN_ID}.ids")
OPERATION_NAME=$(sed -n '2p' "/tmp/ckbackup-restore-e2e-${RUN_ID}.ids")
echo "restore_version=${RESTORE_VERSION} operation=${OPERATION_NAME}"

echo "== 4) Wait HTTP scale-to-zero (optional observe) =="
if [[ "${CHECK_CLUSTER}" == "1" && -n "${rev}" ]]; then
  deadline=$((SECONDS + SCALE_ZERO_TIMEOUT))
  while (( SECONDS < deadline )); do
    actual=$("${KUBECTL}" get revision "${rev}" -n "${NS}" -o jsonpath='{.status.actualReplicas}' 2>/dev/null || echo "1")
    echo "  revision actualReplicas=${actual}" >&2
    [[ "${actual}" == "0" ]] && break
    sleep 10
  done
fi

echo "== 5) Workflow Pod for restore operation =="
if [[ "${CHECK_CLUSTER}" == "1" ]]; then
  for _ in $(seq 1 30); do
    pods=$("${KUBECTL}" get pods -n "${NS}" -l "sap.io/operation=${OPERATION_NAME}" --no-headers 2>/dev/null | wc -l | tr -d ' ')
    if [[ "${pods}" != "0" ]]; then
      "${KUBECTL}" get pods -n "${NS}" -l "sap.io/operation=${OPERATION_NAME}" -o wide
      break
    fi
    sleep 5
  done
fi

echo "== 6) Poll SAP Operation + restore business status =="
deadline=$((SECONDS + WAIT_TIMEOUT))
while (( SECONDS < deadline )); do
  op_body=$(curl_sap "${SAP_API_URL}/api/v1/projects/${PROJECT}/operations/${OPERATION_NAME}" || true)
  phase=$(echo "${op_body}" | json_get "['phase']" 2>/dev/null || echo "?")
  biz=$(echo "${op_body}" | json_get "['businessStatus']" 2>/dev/null || echo "?")
  status_body=$(curl_ckbackup -m 30 "${CKBACKUP_URL}/api/restore/${RESTORE_VERSION}/status" || true)
  task_status=$(echo "${status_body}" | json_get "['status']" 2>/dev/null || echo "?")
  processed=$(echo "${status_body}" | json_get "['processed_shards']" 2>/dev/null || echo "?")
  total=$(echo "${status_body}" | json_get "['total_shards']" 2>/dev/null || echo "?")
  table_name=$(echo "${status_body}" | json_get "['table_name']" 2>/dev/null || echo "?")
  echo "  phase=${phase} business=${biz} restore=${task_status} table=${table_name} shards=${processed}/${total}" >&2
  if [[ "${phase}" == "Succeeded" && "${task_status}" == "completed" ]]; then
    echo "== 7) Restore completion implies row validation passed in worker =="
    echo "${status_body}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('status')=='completed', d
assert d.get('restore_version'), d
print('OK: restore completed for table', d.get('table_name'))
print('restore_version=', d.get('restore_version'))
print('source_backup_version=', d.get('backup_version'))
"
    echo "OK: Workflow Succeeded and restore business completed"
    exit 0
  fi
  if [[ "${phase}" == "Failed" || "${phase}" == "Error" || "${phase}" == "Timeout" ]]; then
    echo "FAIL: operation ended with phase=${phase}" >&2
    echo "${op_body}" >&2
    echo "${status_body}" >&2
    exit 1
  fi
  if [[ "${task_status}" == "failed" || "${task_status}" == "timeout" ]]; then
    err=$(echo "${status_body}" | json_get "['error_message']" 2>/dev/null || echo "")
    echo "FAIL: restore task ${task_status}: ${err}" >&2
    exit 1
  fi
  sleep 15
done

echo "FAIL: timeout after ${WAIT_TIMEOUT}s waiting for restore completion" >&2
exit 1
