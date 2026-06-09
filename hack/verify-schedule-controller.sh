#!/usr/bin/env bash
# controller/GitOps verification for Schedule -> CronJob.
set -euo pipefail

PROJECT="${PROJECT:-myteam}"
SCHEDULE="${SCHEDULE:-nightly-worker}"
NS="sap-${PROJECT}"
KUBECTL="${KUBECTL:-kubectl}"

echo "== Schedule Controller verify =="

if ! command -v "${KUBECTL}" >/dev/null 2>&1 || ! "${KUBECTL}" cluster-info >/dev/null 2>&1; then
  echo "SKIP: kubectl cluster unreachable"
  exit 0
fi

echo "== apply sample Schedule ${SCHEDULE} =="
"${KUBECTL}" apply -f config/samples/schedule_v1alpha1_worker.yaml

echo "== wait Schedule CR =="
"${KUBECTL}" get schedules.sap.ifbiu.com "${SCHEDULE}" -n "${NS}" -o jsonpath='{.spec.cron}{"\n"}'

echo "== observe CronJob if Argo has synced rendered manifest =="
if "${KUBECTL}" get cronjob "${SCHEDULE}" -n "${NS}" >/dev/null 2>&1; then
  "${KUBECTL}" get cronjob "${SCHEDULE}" -n "${NS}" -o wide
  echo "OK: CronJob exists"
else
  echo "WARN: CronJob not found yet. Check deploy repo commit and Argo CD sync."
fi

echo "== Schedule status =="
"${KUBECTL}" get schedules.sap.ifbiu.com "${SCHEDULE}" -n "${NS}" \
  -o jsonpath='{.status.lastRunStatus}{" "}{.status.lastRunMessage}{"\n"}' || true
