#!/usr/bin/env bash
# Render and apply Argo CD bootstrap + apps.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEPLOY_ROOT="$(cd "${ROOT}/../../deploy" && pwd)"
MANIFESTS="${ROOT}/../../manifests/sap/argocd"

DEPLOY_REPO_URL="${DEPLOY_REPO_URL:-http://gitlab.candide.local/sap/deploy.git}"
DEPLOY_REPO_REVISION="${DEPLOY_REPO_REVISION:-main}"
KUBECTL="${KUBECTL:-kubectl}"

render() {
  local src="$1" dst="$2"
  sed -e "s|DEPLOY_REPO_URL_PLACEHOLDER|${DEPLOY_REPO_URL}|g" \
      -e "s|DEPLOY_REPO_REVISION_PLACEHOLDER|${DEPLOY_REPO_REVISION}|g" \
      "${src}" > "${dst}"
}

TMP="$(mktemp -d)"
trap 'rm -rf "${TMP}"' EXIT

echo "== render Argo Applications (repo=${DEPLOY_REPO_URL}) =="
render "${MANIFESTS}/sap-platform.yaml" "${TMP}/sap-platform.yaml"
render "${DEPLOY_ROOT}/argocd/apps/sap-myteam-demo.yaml" "${TMP}/sap-myteam-demo.yaml"
if [[ -f "${DEPLOY_ROOT}/argocd/apps/sap-myteam-myapp.yaml" ]]; then
  render "${DEPLOY_ROOT}/argocd/apps/sap-myteam-myapp.yaml" "${TMP}/sap-myteam-myapp.yaml"
fi
if [[ -f "${DEPLOY_ROOT}/argocd/apps/sap-myteam-hello-http.yaml" ]]; then
  render "${DEPLOY_ROOT}/argocd/apps/sap-myteam-hello-http.yaml" "${TMP}/sap-myteam-hello-http.yaml"
fi

echo "== apply sap-platform (bootstrap) =="
${KUBECTL} apply -f "${TMP}/sap-platform.yaml"

echo "== apply sap-myteam-demo (direct bootstrap; also in deploy/argocd/apps for App of Apps) =="
${KUBECTL} apply -f "${TMP}/sap-myteam-demo.yaml"
if [[ -f "${TMP}/sap-myteam-myapp.yaml" ]]; then
  echo "== apply sap-myteam-myapp =="
  ${KUBECTL} apply -f "${TMP}/sap-myteam-myapp.yaml"
fi
if [[ -f "${TMP}/sap-myteam-hello-http.yaml" ]]; then
  echo "== apply sap-myteam-hello-http =="
  ${KUBECTL} apply -f "${TMP}/sap-myteam-hello-http.yaml"
fi

echo ""
echo "Done. Ensure Argo repository secret exists (see deploy/docs/ARGO_REPOSITORY.md)."
echo "Sync: argocd app sync sap-platform && argocd app sync sap-myteam-demo"
echo "Or wait for automated syncPolicy."
