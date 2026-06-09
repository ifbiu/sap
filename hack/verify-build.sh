#!/usr/bin/env bash
# Build CR → PipelineRun Succeeded → Harbor image with digest.
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
NS="${NS:-sap-myteam}"
APP="${APP:-myapp}"
BUILD_NAME="${BUILD_NAME:-${APP}-build-$(date +%s)}"
TIMEOUT="${TIMEOUT:-900}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "== install pipeline + secrets (idempotent) =="
NS="${NS}" "${ROOT}/hack/install-tekton-pipeline.sh"
NS="${NS}" "${ROOT}/hack/setup-build-secrets.sh"

if [[ "${USE_DEPLOY_REPO:-}" == "1" ]]; then
  echo "== use deploy.git as build source (demo; Dockerfile in repo path) =="
  ${KUBECTL} patch sapapp "${APP}" -n "${NS}" --type=merge -p '{"spec":{"source":{"gitUrl":"http://gitlab.candide.local/sap/deploy.git","branch":"main","dockerfile":"projects/myteam/apps/myapp/Dockerfile","subPath":"./"}}}'
  if [[ -d "${HOME}/Env/deploy/.git" ]]; then
    git -C "${HOME}/Env/deploy" add projects/myteam/apps/myapp/Dockerfile projects/myteam/apps/myapp/index.html 2>/dev/null || true
    git -C "${HOME}/Env/deploy" commit -m "sap: add myapp Dockerfile for build verify" 2>/dev/null || true
    git -C "${HOME}/Env/deploy" push origin main 2>/dev/null || echo "WARN: push deploy repo manually"
  fi
fi

echo "== create Build ${BUILD_NAME} =="
cat <<EOF | ${KUBECTL} apply -f -
apiVersion: sap.ifbiu.com/v1alpha1
kind: Build
metadata:
  name: ${BUILD_NAME}
  namespace: ${NS}
  labels:
    sap.io/project: myteam
    sap.io/application: ${APP}
spec:
  application: ${APP}
  gitRevision: main
  pipelineRef: sap-build-standard
EOF

echo "== wait for Build Succeeded (timeout ${TIMEOUT}s) =="
end=$((SECONDS + TIMEOUT))
while (( SECONDS < end )); do
  phase=$(${KUBECTL} get sapbuild "${BUILD_NAME}" -n "${NS}" -o jsonpath='{.status.phase}' 2>/dev/null || true)
  image=$(${KUBECTL} get sapbuild "${BUILD_NAME}" -n "${NS}" -o jsonpath='{.status.image}' 2>/dev/null || true)
  msg=$(${KUBECTL} get sapbuild "${BUILD_NAME}" -n "${NS}" -o jsonpath='{.status.message}' 2>/dev/null || true)
  echo "  phase=${phase} image=${image}"
  if [[ "${phase}" == "Succeeded" ]]; then
    if [[ "${image}" == *"@sha256:"* ]]; then
      echo "OK: Build.status.image contains digest"
      ${KUBECTL} get pipelinerun "${BUILD_NAME}" -n "${NS}" -o wide 2>/dev/null || true
      echo "== artifact annotation =="
      ${KUBECTL} get sapbuild "${BUILD_NAME}" -n "${NS}" -o jsonpath='{.metadata.annotations.sap\.io/artifact}{"\n"}'
      echo "== verify done =="
      exit 0
    fi
    echo "FAIL: Succeeded but image missing @sha256:"
    exit 1
  fi
  if [[ "${phase}" == "Failed" ]]; then
    echo "FAIL: ${msg}"
    ${KUBECTL} get pipelinerun "${BUILD_NAME}" -n "${NS}" -o yaml 2>/dev/null | tail -40 || true
    exit 1
  fi
  sleep 10
done

echo "FAIL: timeout waiting for build"
exit 1
