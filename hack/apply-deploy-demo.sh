#!/usr/bin/env bash
# Apply demo Knative manifest directly (smoke test when Git/Argo not ready yet).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEPLOY_ROOT="$(cd "${ROOT}/../../deploy" && pwd)"
KUBECTL="${KUBECTL:-kubectl}"

${KUBECTL} apply -k "${DEPLOY_ROOT}/projects/myteam/apps/demo"
echo "Applied ${DEPLOY_ROOT}/projects/myteam/apps/demo"
${KUBECTL} get ksvc demo -n sap-myteam
