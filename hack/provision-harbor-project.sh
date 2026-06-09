#!/usr/bin/env bash
# Semi-automatic Harbor project setup for SAP Project.
# Requires: curl, jq, HARBOR_URL, HARBOR_USER, HARBOR_PASSWORD
#
# Usage:
#   export HARBOR_URL=https://harbor.candide.local
#   export HARBOR_USER=admin HARBOR_PASSWORD='***'
#   ./hack/provision-harbor-project.sh myteam
set -euo pipefail

PROJECT="${1:?project name required, e.g. myteam}"
HARBOR_PROJECT="sap-${PROJECT}"
HARBOR_URL="${HARBOR_URL:-http://harbor.candide.local}"

if [[ -z "${HARBOR_USER:-}" || -z "${HARBOR_PASSWORD:-}" ]]; then
  echo "Set HARBOR_USER and HARBOR_PASSWORD, then re-run."
  echo "Manual: Harbor UI → Projects → New Project → name: ${HARBOR_PROJECT}"
  exit 0
fi

echo "Creating Harbor project ${HARBOR_PROJECT} at ${HARBOR_URL} ..."
curl -sf -u "${HARBOR_USER}:${HARBOR_PASSWORD}" \
  -X POST "${HARBOR_URL}/api/v2.0/projects" \
  -H "Content-Type: application/json" \
  -d "{\"project_name\":\"${HARBOR_PROJECT}\",\"public\":false}" \
  && echo "OK: Harbor project ${HARBOR_PROJECT} created or already exists" \
  || echo "WARN: create failed (project may already exist). Check Harbor UI."

echo ""
echo "Next: create robot account for CI/Tekton and store in sap-${PROJECT} namespace Secret."
