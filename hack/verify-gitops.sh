#!/usr/bin/env bash
# patch Application scaling → controller writes deploy repo → git log shows commit.
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
DEPLOY_PATH="${SAP_DEPLOY_LOCAL_PATH:-$HOME/Env/deploy}"
APP_NS="sap-myteam"
APP_NAME="${APP_NAME:-myapp}"

echo "== patch Application maxScale =="
${KUBECTL} patch sapapp "${APP_NAME}" -n "${APP_NS}" --type=merge -p '{"spec":{"scaling":{"maxScale":7}}}'
sleep 5

echo "== deploy repo log (last 3) =="
if [[ -d "${DEPLOY_PATH}/.git" ]]; then
  git -C "${DEPLOY_PATH}" log -3 --oneline
  if git -C "${DEPLOY_PATH}" log -1 --oneline | grep -q "application/myteam/${APP_NAME}"; then
    echo "OK: commit message references application/myteam/${APP_NAME}"
  else
    echo "WARN: run controller with SAP_GITOPS_ENABLED=true SAP_DEPLOY_LOCAL_PATH=${DEPLOY_PATH}"
  fi
  if grep -q "max-scale: \"7\"" "${DEPLOY_PATH}/projects/myteam/apps/${APP_NAME}/knative.yaml" 2>/dev/null; then
    echo "OK: knative.yaml contains max-scale: 7"
  else
    echo "WARN: knative.yaml not updated yet (check controller logs / gitops env)"
  fi
else
  echo "WARN: ${DEPLOY_PATH} is not a git repo"
fi

echo "== verify done =="
