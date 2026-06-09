#!/usr/bin/env bash
# Apply a single Argo CD Application from deploy/argocd/apps/.
set -euo pipefail

APP_NAME="${1:?usage: install-argocd-app.sh sap-myteam-hello-http}"
KUBECTL="${KUBECTL:-kubectl}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEPLOY_ROOT="$(cd "${ROOT}/../../deploy" && pwd)"
SRC="${DEPLOY_ROOT}/argocd/apps/${APP_NAME}.yaml"

if [[ ! -f "${SRC}" ]]; then
  echo "FAIL: ${SRC} not found"
  exit 1
fi

${KUBECTL} apply -f "${SRC}"
echo "OK: Argo CD Application ${APP_NAME} applied"
${KUBECTL} patch application "${APP_NAME}" -n argocd --type merge -p '{"operation":{"sync":{}}}' 2>/dev/null || true
