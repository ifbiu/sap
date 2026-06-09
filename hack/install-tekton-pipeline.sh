#!/usr/bin/env bash
# Install sap-build-standard Pipeline + Tasks + builder RBAC into a project namespace.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
KUBECTL="${KUBECTL:-kubectl}"
NS="${NS:-sap-myteam}"

echo "==> Tekton pipeline in namespace ${NS}"
${KUBECTL} get ns "${NS}" >/dev/null

TMP="$(mktemp -d)"
trap 'rm -rf "${TMP}"' EXIT
sed "s/namespace: sap-myteam/namespace: ${NS}/g" "${ROOT}/tekton/rbac.yaml" > "${TMP}/rbac.yaml"
${KUBECTL} apply -n "${NS}" -f "${TMP}/rbac.yaml"
${KUBECTL} apply -n "${NS}" -f "${ROOT}/tekton/sap-build-standard.yaml"

echo "OK: sap-build-standard installed in ${NS}"
echo "Next: make setup-build-secrets NS=${NS}"
