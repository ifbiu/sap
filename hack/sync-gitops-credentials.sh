#!/usr/bin/env bash
# Copy GitLab token from Argo CD repo-creds into sap-system .
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
SRC_NS="${SRC_NS:-argocd}"
SRC_SECRET="${SRC_SECRET:-gitlab-repo-creds}"
DST_NS="${DST_NS:-sap-system}"
DST_SECRET="${DST_SECRET:-sap-gitops-credentials}"

PW=$(${KUBECTL} get secret "${SRC_SECRET}" -n "${SRC_NS}" -o jsonpath='{.data.password}' | base64 -d)
${KUBECTL} create secret generic "${DST_SECRET}" -n "${DST_NS}" \
  --from-literal=password="${PW}" \
  --dry-run=client -o yaml | ${KUBECTL} apply -f -
echo "OK: ${DST_NS}/${DST_SECRET} synced from ${SRC_NS}/${SRC_SECRET}"
