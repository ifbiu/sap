#!/usr/bin/env bash
# ckbackup failure paths — sync API errors and async Workflow/Operation failure.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT="${PROJECT:-bill}"
NS="sap-${PROJECT}"
APP="${APP:-ckbackup}"
KUBECTL="${KUBCTL:-kubectl}"
CKBACKUP_URL="${CKBACKUP_URL:-http://${APP}-00003.${NS}.svc.cluster.local}"
SAP_API_URL="${SAP_API_URL:-http://sap-api-server.sap-system.svc.cluster.local:8080}"
SAP_TOKEN="${SAP_TOKEN:-${TOKEN:-dev-token}}"
CKBACKUP_EXEC_POD="${CKBACKUP_EXEC_POD:-}"
TABLE_NAME="${TABLE_NAME:-multi_cloud_monthly_bill_games}"
INVALID_TABLE_NAME="${INVALID_TABLE_NAME:-__sap_e2e_nonexistent_table__}"
WHERE_CONDITION="${WHERE_CONDITION:-bill_month='2099-13-invalid'}"
BACKUP_VERSION="${BACKUP_VERSION:-2099-01-01_0099}"
RESTORE_TABLE_NAME="${RESTORE_TABLE_NAME:-${TABLE_NAME}}"
WAIT_TIMEOUT="${WAIT_TIMEOUT:-1800}"
CHECK_CLUSTER="${CHECK_CLUSTER:-1}"
# sync-backup-invalid | sync-restore-missing | sync-backup-empty-where | async-backup | async-restore | poll-failed | all-sync | all
SCENARIO="${SCENARIO:-all-sync}"
FAIL_EXPECTATION="${FAIL_EXPECTATION:-auto}"
# poll-failed only: existing failed operation + task id
OPERATION_NAME="${OPERATION_NAME:-}"
TASK_ID="${TASK_ID:-}"
TASK_KIND="${TASK_KIND:-backup}"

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

curl_ckbackup_allow_fail() {
  if [[ -n "${CKBACKUP_EXEC_POD}" ]]; then
    "${KUBECTL}" exec -n "${NS}" "${CKBACKUP_EXEC_POD}" -- curl -sS "$@" || true
  else
    curl -sS "$@" || true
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

curl_sap_allow_fail() {
  if [[ -n "${CKBACKUP_EXEC_POD}" ]]; then
    "${KUBECTL}" exec -n "${NS}" "${CKBACKUP_EXEC_POD}" -- \
      curl -sS -H "Authorization: Bearer ${SAP_TOKEN}" "$@" || true
  else
    curl -sS -H "Authorization: Bearer ${SAP_TOKEN}" "$@" || true
  fi
}

is_api_error_body() {
  python3 -c "import json,sys; d=json.load(sys.stdin); sys.exit(0 if d.get('success') is False else 1)" 2>/dev/null
}

has_operation_name() {
  python3 -c "import json,sys; d=json.load(sys.stdin); op=(d.get('operation') or {}); sys.exit(0 if op.get('name') else 1)" 2>/dev/null
}

setup_cluster() {
  if [[ "${CHECK_CLUSTER}" != "1" ]]; then
    return 0
  fi
  if ! command -v "${KUBECTL}" >/dev/null 2>&1 || ! "${KUBECTL}" cluster-info >/dev/null 2>&1; then
    echo "FAIL: kubectl cluster unreachable (set CHECK_CLUSTER=0 to skip)" >&2
    exit 1
  fi
  if [[ -z "${CKBACKUP_EXEC_POD}" ]] && "${KUBECTL}" get pod ckbackup-e2e-probe -n "${NS}" >/dev/null 2>&1; then
    CKBACKUP_EXEC_POD=ckbackup-e2e-probe
    echo "using CKBACKUP_EXEC_POD=${CKBACKUP_EXEC_POD} for in-cluster HTTP"
  fi
}

wake_health() {
  echo "== health =="
  curl_ckbackup -m 120 "${CKBACKUP_URL}/health" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('status')=='ok', d
print('OK: health', d)
"
}

assert_sync_api_error() {
  local label="$1"
  local body="$2"
  if ! echo "${body}" | is_api_error_body; then
    echo "FAIL: ${label}: expected API success=false" >&2
    echo "${body}" >&2
    return 1
  fi
  if echo "${body}" | has_operation_name; then
    echo "FAIL: ${label}: sync error should not include operation.name" >&2
    echo "${body}" >&2
    return 1
  fi
  echo "OK: ${label} rejected at API (sync failure)"
  echo "${body}" | python3 -c "import json,sys; d=json.load(sys.stdin); print('  message:', d.get('message','')[:200])"
}

submit_backup() {
  local table="$1"
  local where="$2"
  curl_ckbackup_allow_fail -m 300 -X POST "${CKBACKUP_URL}/api/backup" \
    -H "Content-Type: application/json" \
    -d "{\"table_name\":\"${table}\",\"where_condition\":\"${where}\"}"
}

submit_restore() {
  local table="$1"
  local backup_ver="$2"
  curl_ckbackup_allow_fail -m 300 -X POST "${CKBACKUP_URL}/api/restore" \
    -H "Content-Type: application/json" \
    -d "{\"table_name\":\"${table}\",\"backup_version\":\"${backup_ver}\"}"
}

parse_submit_ids() {
  local body="$1"
  local kind="$2"
  echo "${body}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
kind=sys.argv[1]
if kind=='backup':
    tid=d.get('backup_version') or d.get('task_id')
else:
    tid=d.get('restore_version') or d.get('task_id')
op=(d.get('operation') or {}).get('name')
assert tid, d
assert op, d
print(tid)
print(op)
" "${kind}"
}

wait_async_failure() {
  local op_name="$1"
  local task_kind="$2"
  local task_id="$3"
  local deadline=$((SECONDS + WAIT_TIMEOUT))
  local status_url
  if [[ "${task_kind}" == "backup" ]]; then
    status_url="${CKBACKUP_URL}/api/backup/${task_id}/status"
  else
    status_url="${CKBACKUP_URL}/api/restore/${task_id}/status"
  fi

  echo "== poll async failure: operation=${op_name} task=${task_id} =="
  while (( SECONDS < deadline )); do
    op_body=$(curl_sap_allow_fail "${SAP_API_URL}/api/v1/projects/${PROJECT}/operations/${op_name}")
    phase=$(echo "${op_body}" | json_get "['phase']" 2>/dev/null || echo "?")
    biz=$(echo "${op_body}" | json_get "['businessStatus']" 2>/dev/null || echo "?")
    msg=$(echo "${op_body}" | json_get "['message']" 2>/dev/null || echo "")
    biz_err=$(echo "${op_body}" | json_get "['business', 'errorMessage']" 2>/dev/null || echo "")

    status_body=$(curl_ckbackup_allow_fail -m 30 "${status_url}")
    task_status=$(echo "${status_body}" | json_get "['status']" 2>/dev/null || echo "?")
    task_err=$(echo "${status_body}" | json_get "['error_message']" 2>/dev/null || echo "")

    echo "  phase=${phase} business=${biz} task=${task_status}" >&2

    local op_terminal=0
    local task_terminal=0
    [[ "${phase}" == "Failed" || "${phase}" == "Error" || "${phase}" == "Timeout" ]] && op_terminal=1
    [[ "${task_status}" == "failed" || "${task_status}" == "timeout" || "${task_status}" == "canceled" ]] && task_terminal=1

    if [[ "${op_terminal}" == "1" && "${task_terminal}" == "1" ]]; then
      echo "OK: Operation phase=${phase} and business task=${task_status}"
      [[ -n "${msg}${biz_err}${task_err}" ]] || echo "WARN: no error message on operation or task" >&2
      verify_console_logs_api "${op_name}" "${phase}"
      verify_workflow_failed "${op_name}"
      return 0
    fi
    if [[ "${phase}" == "Succeeded" && "${task_status}" == "completed" ]]; then
      echo "FAIL: expected failure but got success" >&2
      echo "${op_body}" >&2
      echo "${status_body}" >&2
      return 1
    fi
    sleep 15
  done
  echo "FAIL: timeout waiting for async failure after ${WAIT_TIMEOUT}s" >&2
  return 1
}

verify_console_logs_api() {
  local op_name="$1"
  local phase="$2"
  echo "== SAP logs API (Console 同源) =="
  link_body=$(curl_sap_allow_fail "${SAP_API_URL}/api/v1/projects/${PROJECT}/operations/${op_name}/logs/link")
  logql=$(echo "${link_body}" | json_get "['logQL']" 2>/dev/null || echo "")
  argo=$(echo "${link_body}" | json_get "['argoWorkflowURL']" 2>/dev/null || echo "")
  [[ -n "${logql}" ]] && echo "OK: logs/link logQL present"
  [[ -n "${argo}" ]] && echo "OK: logs/link Argo URL present"

  pri=0
  [[ "${phase}" == "Failed" || "${phase}" == "Error" || "${phase}" == "Timeout" ]] && pri=1
  logs_body=$(curl_sap_allow_fail \
    "${SAP_API_URL}/api/v1/projects/${PROJECT}/operations/${op_name}/logs?tail=50&prioritizeErrors=${pri}")
  line_count=$(echo "${logs_body}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
lines=d.get('lines') or []
print(len(lines))
" 2>/dev/null || echo "0")
  if [[ "${line_count}" != "0" ]]; then
    echo "OK: operation logs returned ${line_count} line(s)"
    echo "${logs_body}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
for ln in (d.get('lines') or [])[:3]:
    print('  log:', (ln.get('line') or ln.get('message') or str(ln))[:160])
" 2>/dev/null || true
  else
    fetch_err=$(echo "${logs_body}" | json_get "['error']" 2>/dev/null || true)
    if [[ -n "${fetch_err}" ]]; then
      echo "WARN: logs API fetch error (Loki/集群观测可能未配置): ${fetch_err}" >&2
    else
      echo "WARN: logs API returned 0 lines (workflow pod 可能已回收)" >&2
    fi
  fi
}

verify_workflow_failed() {
  local op_name="$1"
  if [[ "${CHECK_CLUSTER}" != "1" ]]; then
    return 0
  fi
  wf_phase=$("${KUBECTL}" get workflows.argoproj.io -n "${NS}" "${op_name}" \
    -o jsonpath='{.status.phase}' 2>/dev/null || echo "")
  if [[ "${wf_phase}" == "Failed" || "${wf_phase}" == "Error" ]]; then
    echo "OK: Argo Workflow phase=${wf_phase}"
  elif [[ -n "${wf_phase}" ]]; then
    echo "WARN: Argo Workflow phase=${wf_phase} (expected Failed)" >&2
  else
    echo "WARN: Workflow ${op_name} not found (may be GC'd)" >&2
  fi
}

run_sync_backup_invalid() {
  echo ""
  echo "=== Scenario: sync-backup-invalid ==="
  wake_health
  body=$(submit_backup "${INVALID_TABLE_NAME}" "${WHERE_CONDITION}")
  assert_sync_api_error "invalid table backup" "${body}"
}

run_sync_backup_empty_where() {
  echo ""
  echo "=== Scenario: sync-backup-empty-where ==="
  wake_health
  body=$(submit_backup "${TABLE_NAME}" "bill_month='2099-01'")
  assert_sync_api_error "empty md5 backup" "${body}"
}

run_sync_restore_missing() {
  echo ""
  echo "=== Scenario: sync-restore-missing ==="
  wake_health
  body=$(submit_restore "${RESTORE_TABLE_NAME}" "${BACKUP_VERSION}")
  assert_sync_api_error "missing backup restore" "${body}"
}

run_async_backup() {
  echo ""
  echo "=== Scenario: async-backup ==="
  wake_health
  body=$(submit_backup "${TABLE_NAME}" "${WHERE_CONDITION}")
  if echo "${body}" | is_api_error_body; then
    if [[ "${FAIL_EXPECTATION}" == "async" ]]; then
      echo "BLOCKED: backup failed at API before Operation (ClickHouse/配置?)" >&2
      echo "${body}" >&2
      return 2
    fi
    echo "SKIP async-backup: API sync error (use sync scenario or fix CH)"
    echo "${body}" | python3 -c "import json,sys; d=json.load(sys.stdin); print('  message:', d.get('message','')[:200])"
    return 0
  fi
  if ! echo "${body}" | has_operation_name; then
    echo "FAIL: async-backup expected operation in response" >&2
    echo "${body}" >&2
    return 1
  fi
  mapfile -t ids < <(parse_submit_ids "${body}" backup)
  wait_async_failure "${ids[1]}" backup "${ids[0]}"
}

run_async_restore() {
  echo ""
  echo "=== Scenario: async-restore ==="
  if [[ -z "${BACKUP_VERSION}" ]]; then
    echo "SKIP async-restore: BACKUP_VERSION required (completed backup)" >&2
    return 0
  fi
  wake_health
  body=$(submit_restore "${RESTORE_TABLE_NAME}" "${BACKUP_VERSION}")
  if echo "${body}" | is_api_error_body; then
    if [[ "${FAIL_EXPECTATION}" == "async" ]]; then
      echo "BLOCKED: restore failed at API" >&2
      echo "${body}" >&2
      return 2
    fi
    echo "SKIP async-restore: API sync error"
    return 0
  fi
  mapfile -t ids < <(parse_submit_ids "${body}" restore)
  wait_async_failure "${ids[1]}" restore "${ids[0]}"
}

run_poll_failed() {
  echo ""
  echo "=== Scenario: poll-failed ==="
  if [[ -z "${OPERATION_NAME}" || -z "${TASK_ID}" ]]; then
    echo "FAIL: poll-failed needs OPERATION_NAME and TASK_ID" >&2
    return 1
  fi
  wake_health
  wait_async_failure "${OPERATION_NAME}" "${TASK_KIND}" "${TASK_ID}"
}

run_scenario() {
  local name="$1"
  local rc=0
  "run_${name}" || rc=$?
  if [[ "${rc}" == "2" ]]; then
    echo "ENV_BLOCKED: scenario ${name}" >&2
    return 2
  fi
  return "${rc}"
}

echo "== ckbackup failure E2E =="
echo "project=${PROJECT} scenario=${SCENARIO} ckbackup=${CKBACKUP_URL}"
setup_cluster

blocked=0
failed=0

run_one() {
  local fn="$1"
  if ! run_scenario "${fn}"; then
    local rc=$?
    if [[ "${rc}" == "2" ]]; then
      blocked=$((blocked + 1))
    else
      failed=$((failed + 1))
    fi
  fi
}

case "${SCENARIO}" in
  sync-backup-invalid) run_one sync_backup_invalid ;;
  sync-backup-empty-where) run_one sync_backup_empty_where ;;
  sync-restore-missing) run_one sync_restore_missing ;;
  async-backup) run_one async_backup ;;
  async-restore) run_one async_restore ;;
  poll-failed) run_one poll_failed ;;
  all-sync)
    run_one sync_backup_invalid
    run_one sync_backup_empty_where
    run_one sync_restore_missing
    ;;
  all)
    run_one sync_backup_invalid
    run_one sync_backup_empty_where
    run_one sync_restore_missing
    run_one async_backup
    run_one async_restore
    ;;
  *)
    echo "usage: SCENARIO=sync-backup-invalid|sync-backup-empty-where|sync-restore-missing|async-backup|async-restore|poll-failed|all-sync|all" >&2
    exit 1
    ;;
esac

echo ""
echo "== summary: failed=${failed} blocked=${blocked} =="
if [[ "${failed}" -gt 0 ]]; then
  exit 1
fi
if [[ "${blocked}" -gt 0 ]]; then
  exit 2
fi
exit 0
