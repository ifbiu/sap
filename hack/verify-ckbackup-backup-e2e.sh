#!/usr/bin/env bash
# ckbackup backup end-to-end — HTTP submit → scale-to-zero → Workflow → completed.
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
WHERE_CONDITION="${WHERE_CONDITION:-bill_month='2099-01'}"
WAIT_TIMEOUT="${WAIT_TIMEOUT:-3600}"
SCALE_ZERO_TIMEOUT="${SCALE_ZERO_TIMEOUT:-600}"
SCALE_ZERO_IDLE="${SCALE_ZERO_IDLE:-90}"
RUN_ID="${RUN_ID:-$(date +%s)}"
CHECK_CLUSTER="${CHECK_CLUSTER:-1}"
SKIP_BACKUP_SUBMIT="${SKIP_BACKUP_SUBMIT:-0}"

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

echo "== ckbackup backup E2E =="
echo "project=${PROJECT} ns=${NS} ckbackup=${CKBACKUP_URL}"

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

echo "== 1) Knative revision scale baseline =="
if [[ "${CHECK_CLUSTER}" == "1" ]]; then
  "${KUBECTL}" get ksvc "${APP}" -n "${NS}" -o wide || true
  rev=$("${KUBECTL}" get ksvc "${APP}" -n "${NS}" -o jsonpath='{.status.latestReadyRevisionName}' 2>/dev/null || true)
  if [[ -n "${rev}" ]]; then
  actual=$("${KUBECTL}" get revision "${rev}" -n "${NS}" -o jsonpath='{.status.actualReplicas}' 2>/dev/null || echo "?")
  echo "latestReadyRevision=${rev} actualReplicas=${actual}"
  fi
fi

echo "== 2) Wake ckbackup HTTP (cold start) =="
curl_ckbackup -m 120 "${CKBACKUP_URL}/health" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('status')=='ok', d
print('OK: health', d)
"
if [[ "${CKBACKUP_GATEWAY_URL}" != "${CKBACKUP_URL}" ]]; then
  curl_ckbackup -m 120 "${CKBACKUP_GATEWAY_URL}/health" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('status')=='ok', d
print('OK: gateway health', d)
"
fi

if [[ "${SKIP_BACKUP_SUBMIT}" == "1" ]]; then
  echo "SKIP_BACKUP_SUBMIT=1: stopping before /api/backup"
  exit 0
fi

echo "== 3) POST /api/backup =="
backup_body=$(curl_ckbackup -m 300 -X POST "${CKBACKUP_URL}/api/backup" \
  -H "Content-Type: application/json" \
  -d "{\"table_name\":\"${TABLE_NAME}\",\"where_condition\":\"${WHERE_CONDITION}\"}" || true)

if echo "${backup_body}" | python3 -c "import json,sys; d=json.load(sys.stdin); sys.exit(0 if d.get('success') is False else 1)" 2>/dev/null; then
  echo "FAIL: backup API returned error:" >&2
  echo "${backup_body}" >&2
  echo "" >&2
  echo "常见原因：ClickHouse 从集群内不可达、表名/WHERE 无数据、Apollo 配置错误。" >&2
  echo "修复网络/配置后重试: TABLE_NAME=... WHERE_CONDITION=... $0" >&2
  exit 2
fi

echo "${backup_body}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
bv=d.get('backup_version') or d.get('task_id')
op=(d.get('operation') or {}).get('name')
assert bv, d
assert op, 'missing operation.name in backup response: %r' % d
print('OK: backup_version=%s operation=%s' % (bv, op))
print(bv)
print(op)
" >"/tmp/ckbackup-e2e-${RUN_ID}.ids"

BACKUP_VERSION=$(sed -n '1p' "/tmp/ckbackup-e2e-${RUN_ID}.ids")
OPERATION_NAME=$(sed -n '2p' "/tmp/ckbackup-e2e-${RUN_ID}.ids")
echo "backup_version=${BACKUP_VERSION} operation=${OPERATION_NAME}"

echo "== 4) Wait HTTP scale-to-zero =="
if [[ "${CHECK_CLUSTER}" == "1" && -n "${rev:-}" ]]; then
  deadline=$((SECONDS + SCALE_ZERO_TIMEOUT))
  scaled_zero=0
  while (( SECONDS < deadline )); do
    actual=$("${KUBECTL}" get revision "${rev}" -n "${NS}" -o jsonpath='{.status.actualReplicas}' 2>/dev/null || echo "1")
    echo "  revision actualReplicas=${actual}" >&2
    if [[ "${actual}" == "0" ]]; then
      scaled_zero=1
      break
    fi
    sleep 10
  done
  if [[ "${scaled_zero}" != "1" ]]; then
    echo "WARN: revision did not scale to 0 within ${SCALE_ZERO_TIMEOUT}s (may need longer idle)" >&2
  else
    echo "OK: Knative revision scaled to 0"
  fi
fi

echo "== 5) Workflow Pod still running =="
if [[ "${CHECK_CLUSTER}" == "1" ]]; then
  wf_seen=0
  for _ in $(seq 1 30); do
    pods=$("${KUBECTL}" get pods -n "${NS}" -l "sap.io/operation=${OPERATION_NAME}" --no-headers 2>/dev/null | wc -l | tr -d ' ')
    if [[ "${pods}" != "0" ]]; then
      wf_seen=1
      "${KUBECTL}" get pods -n "${NS}" -l "sap.io/operation=${OPERATION_NAME}" -o wide
      break
    fi
    sleep 5
  done
  if [[ "${wf_seen}" != "1" ]]; then
    wf=$("${KUBECTL}" get workflows.argoproj.io -n "${NS}" "${OPERATION_NAME}" --no-headers 2>/dev/null | wc -l | tr -d ' ')
    if [[ "${wf}" != "0" ]]; then
      wf_seen=1
      "${KUBECTL}" get workflows.argoproj.io -n "${NS}" "${OPERATION_NAME}" -o wide || true
    fi
  fi
  if [[ "${wf_seen}" != "1" ]]; then
    echo "WARN: no Workflow pod found yet for sap.io/operation=${OPERATION_NAME}" >&2
  else
    echo "OK: Workflow workload observed while HTTP scaled down"
  fi
fi

echo "== 6) Poll SAP Operation + ckbackup business status =="
deadline=$((SECONDS + WAIT_TIMEOUT))
while (( SECONDS < deadline )); do
  op_body=$(curl_sap "${SAP_API_URL}/api/v1/projects/${PROJECT}/operations/${OPERATION_NAME}" || true)
  phase=$(echo "${op_body}" | json_get "['phase']" 2>/dev/null || echo "?")
  biz=$(echo "${op_body}" | json_get "['businessStatus']" 2>/dev/null || echo "?")
  status_body=$(curl_ckbackup -m 30 "${CKBACKUP_URL}/api/backup/${BACKUP_VERSION}/status" || true)
  task_status=$(echo "${status_body}" | json_get "['status']" 2>/dev/null || echo "?")
  processed=$(echo "${status_body}" | json_get "['processed_shards']" 2>/dev/null || echo "?")
  total=$(echo "${status_body}" | json_get "['total_shards']" 2>/dev/null || echo "?")
  echo "  phase=${phase} business=${biz} task=${task_status} shards=${processed}/${total}" >&2
  if [[ "${phase}" == "Succeeded" && "${task_status}" == "completed" ]]; then
    echo "OK: Workflow Succeeded and business completed"
    echo "${op_body}"
    echo "${status_body}"
    exit 0
  fi
  if [[ "${phase}" == "Failed" || "${phase}" == "Error" || "${phase}" == "Timeout" ]]; then
    echo "FAIL: operation ended with phase=${phase}" >&2
    echo "${op_body}" >&2
    echo "${status_body}" >&2
    exit 1
  fi
  if [[ "${task_status}" == "failed" || "${task_status}" == "timeout" ]]; then
    echo "FAIL: business task ${task_status}" >&2
    echo "${status_body}" >&2
    exit 1
  fi
  sleep 15
done

echo "FAIL: timeout after ${WAIT_TIMEOUT}s waiting for completion" >&2
exit 1
