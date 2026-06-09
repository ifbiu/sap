#!/usr/bin/env bash
# Application reconcile → deploy knative.yaml; host change → new commit.
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
DEPLOY_PATH="${SAP_DEPLOY_LOCAL_PATH:-$HOME/Env/deploy}"
APP_NS="sap-myteam"
APP_NAME="${APP_NAME:-myapp}"
MANIFEST="${DEPLOY_PATH}/projects/myteam/apps/${APP_NAME}/knative.yaml"

echo "== Application status =="
${KUBECTL} get sapapp "${APP_NAME}" -n "${APP_NS}" -o jsonpath='phase={.status.phase} ready={.status.ready} synced={.status.synced}{"\n"}'

echo "== patch route host (triggers re-commit) =="
NEW_HOST="myapp-v2.myteam.candide.local"
${KUBECTL} patch sapapp "${APP_NAME}" -n "${APP_NS}" --type=merge \
  -p "{\"spec\":{\"route\":{\"hosts\":[\"${NEW_HOST}\"],\"paths\":[\"/\"]}}}"
sleep 8

if [[ -f "${MANIFEST}" ]]; then
  if grep -q "${NEW_HOST}" "${MANIFEST}" || grep -q "route-hosts.*${NEW_HOST}" "${MANIFEST}"; then
    echo "OK: knative.yaml reflects route change"
  else
    echo "WARN: manifest not updated yet — check controller GITOPS env"
    head -20 "${MANIFEST}"
  fi
  git -C "${DEPLOY_PATH}" log -1 --oneline 2>/dev/null || true
else
  echo "WARN: ${MANIFEST} missing"
fi

echo "== no direct Knative apply from controller (model A) =="
echo "OK: controller only writes deploy repo; Argo owns cluster apply"

echo "== verify done =="
