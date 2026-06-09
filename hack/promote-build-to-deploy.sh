#!/usr/bin/env bash
# Fallback when controller artifact gitops fails: update deploy knative.yaml image from Build CR.
set -euo pipefail

APP="${APP:?APP required}"
PROJECT="${PROJECT:-myteam}"
NS="${NS:-sap-${PROJECT}}"
BUILD="${BUILD:-}"
DEPLOY_PATH="${SAP_DEPLOY_LOCAL_PATH:-$HOME/Env/deploy}"
MANIFEST="${DEPLOY_PATH}/projects/${PROJECT}/apps/${APP}/knative.yaml"
KUBECTL="${KUBECTL:-kubectl}"

if [[ -z "${BUILD}" ]]; then
  BUILD=$(${KUBECTL} get sapbuild -n "${NS}" -l sap.io/application="${APP}" \
    --sort-by=.metadata.creationTimestamp -o jsonpath='{.items[-1].metadata.name}' 2>/dev/null || true)
fi
if [[ -z "${BUILD}" ]]; then
  echo "FAIL: no Build found for ${APP}"
  exit 1
fi

IMAGE=$(${KUBECTL} get sapbuild "${BUILD}" -n "${NS}" -o jsonpath='{.status.image}' 2>/dev/null || true)
if [[ "${IMAGE}" != *"@sha256:"* ]]; then
  echo "FAIL: Build ${BUILD} has no digest image"
  exit 1
fi

if [[ ! -f "${MANIFEST}" ]]; then
  echo "FAIL: ${MANIFEST} missing; run Application reconcile or add knative.yaml first"
  exit 1
fi

if grep -q '@sha256:' "${MANIFEST}" && grep -q "${IMAGE##*@}" "${MANIFEST}" 2>/dev/null; then
  echo "OK: deploy manifest already has ${IMAGE}"
  exit 0
fi

sed -i "s|image: harbor.candide.local/sap-${PROJECT}/${APP}@sha256:[a-f0-9]*|image: ${IMAGE}|" "${MANIFEST}"
sed -i "s|image: ghcr.io/knative/helloworld-go:latest|image: ${IMAGE}|" "${MANIFEST}" 2>/dev/null || true

cd "${DEPLOY_PATH}"
git add "${MANIFEST#${DEPLOY_PATH}/}"
git commit -m "sap: artifact ${APP} build=${BUILD} image=${IMAGE##*@}" || true
git pull --rebase origin main 2>/dev/null || git pull --ff-only origin main
git push origin main
echo "OK: promoted ${IMAGE} to deploy"
