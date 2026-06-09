#!/usr/bin/env bash
# Apply Project namespace + hello-http Application (no Knative YAML).
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

${KUBECTL} apply -f "${ROOT}/config/samples/namespace.yaml"
${KUBECTL} apply -f "${ROOT}/config/samples/project_v1alpha1_myteam.yaml"
"${ROOT}/hack/ensure-knative-domain-claims.sh"

${KUBECTL} apply -f "${ROOT}/config/samples/application_v1alpha1_hello.yaml"

ARGO_APP="sap-myteam-hello-http"
if [[ -f "${ROOT}/../../deploy/argocd/apps/${ARGO_APP}.yaml" ]]; then
  chmod +x "${ROOT}/hack/install-argocd-app.sh"
  "${ROOT}/hack/install-argocd-app.sh" "${ARGO_APP}" || echo "WARN: apply ${ARGO_APP} manually"
fi

echo "OK: Application hello-http applied (GitOps + Argo CD ${ARGO_APP})"
