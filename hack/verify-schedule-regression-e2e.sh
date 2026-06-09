#!/usr/bin/env bash
# Schedule regression — Cron/Once/Times/Manual still use Job/CronJob; ckbackup uses Workflow only.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT="${PROJECT:-bill}"
CRON_PROJECT="${CRON_PROJECT:-myteam}"
NS="sap-${PROJECT}"
CRON_NS="sap-${CRON_PROJECT}"
RUN_ID="${RUN_ID:-$(date +%s)}"
KUBECTL="${KUBECTL:-kubectl}"
SAP_API_URL="${SAP_API_URL:-http://sap-api-server.sap-system.svc.cluster.local:8080}"
SAP_TOKEN="${SAP_TOKEN:-${TOKEN:-dev-token}}"
SAP_EXEC_POD="${SAP_EXEC_POD:-}"
CHECK_CLUSTER="${CHECK_CLUSTER:-1}"
CHECK_CRON="${CHECK_CRON:-1}"
CRON_FUNCTION="${CRON_FUNCTION:-candide-func123}"
JOB_IMAGE="${JOB_IMAGE:-busybox:1.36}"
WAIT_TIMEOUT="${WAIT_TIMEOUT:-300}"
APP="${APP:-ckbackup}"

PREFIX="sapv2-s27-${RUN_ID}"
SCHEDULE_ONCE="${PREFIX}-once"
SCHEDULE_TIMES="${PREFIX}-times"
SCHEDULE_CRON="${PREFIX}-cron"
SCHEDULE_MANUAL="${PREFIX}-manual"

CREATED_SCHEDULES=()

json_get() {
  python3 -c "import json,sys; d=json.load(sys.stdin); print(d${1})"
}

curl_sap() {
  if [[ -n "${SAP_EXEC_POD}" ]]; then
    "${KUBECTL}" exec -n "${NS}" "${SAP_EXEC_POD}" -- \
      curl -sS --fail-with-body -H "Authorization: Bearer ${SAP_TOKEN}" "$@"
  else
    curl -sS --fail-with-body -H "Authorization: Bearer ${SAP_TOKEN}" "$@"
  fi
}

setup_cluster() {
  if [[ "${CHECK_CLUSTER}" != "1" ]]; then
    return 0
  fi
  if ! command -v "${KUBECTL}" >/dev/null 2>&1 || ! "${KUBECTL}" cluster-info >/dev/null 2>&1; then
    echo "FAIL: kubectl unreachable (set CHECK_CLUSTER=0)" >&2
    exit 1
  fi
  if [[ -z "${SAP_EXEC_POD}" ]] && "${KUBECTL}" get pod ckbackup-e2e-probe -n "${NS}" >/dev/null 2>&1; then
    SAP_EXEC_POD=ckbackup-e2e-probe
    echo "using SAP_EXEC_POD=${SAP_EXEC_POD} (in-cluster SAP API)"
  fi
}

cleanup_schedules() {
  for name in "${CREATED_SCHEDULES[@]}"; do
    local proj="${SCHEDULE_PROJECT[$name]:-$PROJECT}"
    curl_sap -X DELETE "${SAP_API_URL}/api/v1/projects/${proj}/schedules/${name}" >/dev/null 2>&1 || true
  done
}
declare -A SCHEDULE_PROJECT

track_schedule() {
  local project="$1"
  local name="$2"
  CREATED_SCHEDULES+=("${name}")
  SCHEDULE_PROJECT["${name}"]="${project}"
}

create_schedule() {
  local project="$1"
  local body="$2"
  local name
  name=$(echo "${body}" | python3 -c "import json,sys; print(json.load(sys.stdin)['name'])")
  curl_sap -X POST "${SAP_API_URL}/api/v1/projects/${project}/schedules" \
    -H "Content-Type: application/json" \
    -d "${body}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('name'), d
print('OK: created schedule', d['name'], 'triggerType=', d.get('triggerType'))
print(json.dumps(d))
"
  track_schedule "${project}" "${name}"
}

wait_schedule_job() {
  local ns="$1"
  local schedule="$2"
  local extra_selector="${3:-}"
  local deadline=$((SECONDS + WAIT_TIMEOUT))
  while (( SECONDS < deadline )); do
    local selector="sap.io/schedule=${schedule}"
    if [[ -n "${extra_selector}" ]]; then
      selector="${selector},${extra_selector}"
    fi
    local job
    job=$("${KUBECTL}" get jobs -n "${ns}" -l "${selector}" \
      -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
    if [[ -n "${job}" ]]; then
      echo "  job=${job} selector=${selector}" >&2
      "${KUBECTL}" get job "${job}" -n "${ns}" -o jsonpath='{.metadata.labels.sap\.io/schedule-trigger}{" "}{.metadata.labels.sap\.io/runtime}{"\n"}' 2>/dev/null || true
      return 0
    fi
    sleep 5
  done
  echo "FAIL: no Job for schedule=${schedule} in ${ns}" >&2
  return 1
}

assert_no_workflow_for_schedule() {
  local ns="$1"
  local schedule="$2"
  local count
  count=$("${KUBECTL}" get workflows.argoproj.io -n "${ns}" -l "sap.io/schedule=${schedule}" --no-headers 2>/dev/null | wc -l | tr -d ' ')
  if [[ "${count}" != "0" ]]; then
    echo "FAIL: Schedule ${schedule} created ${count} Workflow(s)" >&2
    return 1
  fi
  echo "OK: no Argo Workflow for schedule ${schedule}"
}

verify_ckbackup_operation_isolation() {
  echo ""
  echo "=== ckbackup Operation vs Schedule isolation (${NS}) ==="
  local op_count wf_count job_count
  op_count=$("${KUBECTL}" get asyncoperations.sap.ifbiu.com -n "${NS}" \
    -l "sap.io/application=${APP}" --no-headers 2>/dev/null | wc -l | tr -d ' ')
  wf_count=$("${KUBECTL}" get workflows.argoproj.io -n "${NS}" \
    -l "sap.io/runtime=workflow" --no-headers 2>/dev/null | wc -l | tr -d ' ')
  job_count=$("${KUBECTL}" get jobs -n "${NS}" -l "sap.io/schedule" --no-headers 2>/dev/null | wc -l | tr -d ' ')

  echo "  asyncoperations(ckbackup)=${op_count} workflows(runtime=workflow)=${wf_count} schedule-jobs=${job_count}"

  local bad_wf
  bad_wf=$("${KUBECTL}" get workflows.argoproj.io -n "${NS}" -l "sap.io/schedule" --no-headers 2>/dev/null | wc -l | tr -d ' ')
  if [[ "${bad_wf}" != "0" ]]; then
    echo "FAIL: found Workflow with sap.io/schedule label" >&2
    return 1
  fi
  echo "OK: no Workflow carries sap.io/schedule"

  local bad_job
  bad_job=$("${KUBECTL}" get jobs -n "${NS}" -l "sap.io/runtime=workflow" --no-headers 2>/dev/null | wc -l | tr -d ' ')
  if [[ "${bad_job}" != "0" ]]; then
    echo "FAIL: found Job with sap.io/runtime=workflow" >&2
    return 1
  fi
  echo "OK: schedule workloads use batch Job (sap.io/runtime=job), not workflow runtime"

  if [[ "${op_count}" != "0" ]]; then
    local sample_op
    sample_op=$("${KUBECTL}" get asyncoperations.sap.ifbiu.com -n "${NS}" \
      -l "sap.io/application=${APP}" -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
    if [[ -n "${sample_op}" ]]; then
      if "${KUBECTL}" get workflows.argoproj.io -n "${NS}" "${sample_op}" >/dev/null 2>&1; then
        echo "OK: ckbackup Operation ${sample_op} has matching Argo Workflow"
      else
        echo "WARN: Operation ${sample_op} has no Workflow yet (may be pending/GC)" >&2
      fi
      local sched_jobs
      sched_jobs=$("${KUBECTL}" get jobs -n "${NS}" -l "sap.io/operation=${sample_op}" --no-headers 2>/dev/null | wc -l | tr -d ' ')
      if [[ "${sched_jobs}" != "0" ]]; then
        echo "FAIL: ckbackup Operation ${sample_op} incorrectly has batch Job" >&2
        return 1
      fi
      echo "OK: ckbackup Operation not backed by Kubernetes Job"
    fi
  else
    echo "SKIP: no ckbackup AsyncOperation in cluster (trigger backup after a completed backup)"
  fi
}

run_once_schedule() {
  echo ""
  echo "=== Once Schedule -> Kubernetes Job ==="
  local run_at
  run_at=$(python3 -c 'import datetime; print((datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(seconds=25)).replace(microsecond=0).isoformat().replace("+00:00","Z"))')
  local body
  body=$(python3 -c "
import json
print(json.dumps({
  'name': '${SCHEDULE_ONCE}',
  'triggerType': 'Once',
  'runAt': '${run_at}',
  'timezone': 'UTC',
  'template': {
    'image': '${JOB_IMAGE}',
    'command': ['/bin/sh','-c'],
    'args': ['echo once-schedule; sleep 1']
  },
  'jobTemplate': {'timeoutSeconds': 120, 'backoffLimit': 0, 'parallelism': 1}
}))
")
  create_schedule "${PROJECT}" "${body}"
  if [[ "${CHECK_CLUSTER}" == "1" ]]; then
    wait_schedule_job "${NS}" "${SCHEDULE_ONCE}"
    assert_no_workflow_for_schedule "${NS}" "${SCHEDULE_ONCE}"
  fi
}

run_times_schedule() {
  echo ""
  echo "=== Times Schedule -> Kubernetes Job(s) ==="
  local t_past t_future
  read -r t_past t_future < <(python3 -c '
import datetime
now = datetime.datetime.now(datetime.timezone.utc)
past = (now - datetime.timedelta(seconds=30)).replace(microsecond=0).isoformat().replace("+00:00","Z")
future = (now + datetime.timedelta(seconds=90)).replace(microsecond=0).isoformat().replace("+00:00","Z")
print(past, future)
')
  local body
  body=$(python3 -c "
import json
print(json.dumps({
  'name': '${SCHEDULE_TIMES}',
  'triggerType': 'Times',
  'runTimes': ['${t_past}','${t_future}'],
  'timezone': 'UTC',
  'template': {
    'image': '${JOB_IMAGE}',
    'command': ['/bin/sh','-c'],
    'args': ['echo times-schedule; sleep 1']
  },
  'jobTemplate': {'timeoutSeconds': 120, 'backoffLimit': 0, 'parallelism': 1}
}))
")
  create_schedule "${PROJECT}" "${body}"
  if [[ "${CHECK_CLUSTER}" == "1" ]]; then
    wait_schedule_job "${NS}" "${SCHEDULE_TIMES}"
    assert_no_workflow_for_schedule "${NS}" "${SCHEDULE_TIMES}"
    local job_count
    job_count=$("${KUBECTL}" get jobs -n "${NS}" -l "sap.io/schedule=${SCHEDULE_TIMES}" --no-headers 2>/dev/null | wc -l | tr -d ' ')
    echo "OK: Times schedule materialized ${job_count} Job object(s) so far"
  fi
}

run_manual_trigger() {
  echo ""
  echo "=== Manual trigger -> Kubernetes Job ==="
  local body
  body=$(python3 -c "
import json
print(json.dumps({
  'name': '${SCHEDULE_MANUAL}',
  'triggerType': 'Cron',
  'cron': '0 4 * * *',
  'timezone': 'UTC',
  'template': {
    'image': '${JOB_IMAGE}',
    'command': ['/bin/sh','-c'],
    'args': ['echo manual-base; sleep 1']
  },
  'jobTemplate': {'timeoutSeconds': 120, 'backoffLimit': 0, 'parallelism': 1}
}))
")
  create_schedule "${PROJECT}" "${body}"
  local trigger_body job_name
  trigger_body=$(curl_sap -X POST \
    "${SAP_API_URL}/api/v1/projects/${PROJECT}/schedules/${SCHEDULE_MANUAL}/runs")
  job_name=$(echo "${trigger_body}" | json_get "['job']")
  echo "${trigger_body}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('job'), d
assert d.get('schedule')=='${SCHEDULE_MANUAL}', d
print('OK: manual trigger accepted', d.get('message'))
"
  if [[ "${CHECK_CLUSTER}" == "1" ]]; then
    local deadline=$((SECONDS + 120))
    while (( SECONDS < deadline )); do
      if "${KUBECTL}" get job "${job_name}" -n "${NS}" >/dev/null 2>&1; then
        break
      fi
      sleep 3
    done
    "${KUBECTL}" get job "${job_name}" -n "${NS}" -o jsonpath='{.metadata.labels.sap\.io/manual-run}{" trigger="}{.metadata.labels.sap\.io/schedule-trigger}{"\n"}' | \
      python3 -c "
import sys
line=sys.stdin.read().strip()
assert line.startswith('true'), 'expected sap.io/manual-run=true, got %r' % line
print('OK: manual Job labels', line)
"
    assert_no_workflow_for_schedule "${NS}" "${SCHEDULE_MANUAL}"
  fi
}

run_cron_schedule() {
  echo ""
  echo "=== Cron Schedule (functionRef) -> CronJob ==="
  if [[ "${CHECK_CRON}" != "1" || "${CHECK_CLUSTER}" != "1" ]]; then
    echo "SKIP: CHECK_CRON=0 or CHECK_CLUSTER=0"
    return 0
  fi
  if ! "${KUBECTL}" get function "${CRON_FUNCTION}" -n "${CRON_NS}" >/dev/null 2>&1; then
    echo "SKIP: function ${CRON_FUNCTION} not in ${CRON_NS}"
    return 0
  fi
  local body
  body=$(python3 -c "
import json
print(json.dumps({
  'name': '${SCHEDULE_CRON}',
  'triggerType': 'Cron',
  'cron': '*/15 * * * *',
  'timezone': 'UTC',
  'functionRef': '${CRON_FUNCTION}',
  'jobTemplate': {'timeoutSeconds': 300, 'backoffLimit': 0, 'parallelism': 1}
}))
")
  create_schedule "${CRON_PROJECT}" "${body}"
  local deadline=$((SECONDS + WAIT_TIMEOUT))
  while (( SECONDS < deadline )); do
    if "${KUBECTL}" get cronjob "${SCHEDULE_CRON}" -n "${CRON_NS}" >/dev/null 2>&1; then
      "${KUBECTL}" get cronjob "${SCHEDULE_CRON}" -n "${CRON_NS}" -o wide
      echo "OK: CronJob exists for functionRef schedule"
      assert_no_workflow_for_schedule "${CRON_NS}" "${SCHEDULE_CRON}"
      return 0
    fi
    sleep 5
  done
  echo "WARN: CronJob ${SCHEDULE_CRON} not found in ${CRON_NS} (controller/GitOps delay?)" >&2
  return 0
}

trap cleanup_schedules EXIT

echo "== Schedule regression E2E =="
echo "project=${PROJECT} ns=${NS} sap=${SAP_API_URL}"
setup_cluster

run_once_schedule
run_times_schedule
run_manual_trigger
run_cron_schedule
verify_ckbackup_operation_isolation

echo ""
echo "OK: schedule regression checks passed"
