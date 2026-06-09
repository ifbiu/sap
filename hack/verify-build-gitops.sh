#!/usr/bin/env bash
# Build Succeeded → deploy knative.yaml image digest → Application status.
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
NS="${NS:-sap-myteam}"
APP="${APP:-myapp}"
DEPLOY_PATH="${SAP_DEPLOY_LOCAL_PATH:-$HOME/Env/deploy}"
MANIFEST="${DEPLOY_PATH}/projects/myteam/apps/${APP}/knative.yaml"

echo "== latest Build for ${APP} =="
BUILD=$(${KUBECTL} get sapbuild -n "${NS}" -l sap.io/application="${APP}" \
  --sort-by=.metadata.creationTimestamp -o jsonpath='{.items[-1].metadata.name}' 2>/dev/null || true)
if [[ -z "${BUILD}" ]]; then
  BUILD=$(${KUBECTL} get sapbuild -n "${NS}" --sort-by=.metadata.creationTimestamp -o jsonpath='{.items[-1].metadata.name}' 2>/dev/null || true)
fi
echo "build=${BUILD}"
${KUBECTL} get sapbuild "${BUILD}" -n "${NS}" -o jsonpath='phase={.status.phase} image={.status.image}{"\n"}' 2>/dev/null || true
${KUBECTL} get sapbuild "${BUILD}" -n "${NS}" -o jsonpath='gitops={.metadata.annotations.sap\.io/artifact-gitops-commit}{"\n"}' 2>/dev/null || true

echo "== Application status =="
${KUBECTL} get sapapp "${APP}" -n "${NS}" -o jsonpath='phase={.status.phase} build={.status.build} image={.status.image}{"\n"}'

if [[ -d "${DEPLOY_PATH}/.git" ]]; then
  git -C "${DEPLOY_PATH}" pull --ff-only 2>/dev/null || true
fi

if [[ -f "${MANIFEST}" ]]; then
  echo "== knative.yaml image line =="
  grep -E 'image:|harbor\.candide\.local' "${MANIFEST}" | head -5 || true
  if grep -q '@sha256:' "${MANIFEST}"; then
    echo "OK: deploy manifest contains digest reference"
  else
    echo "WARN: digest not in ${MANIFEST} yet"
  fi
  git -C "${DEPLOY_PATH}" log -3 --oneline 2>/dev/null | head -3 || true
fi

echo "== verify done =="
