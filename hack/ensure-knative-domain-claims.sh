#!/usr/bin/env bash
# Ensure ClusterDomainClaim + config-network for Application.spec.route.hosts.
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MANIFESTS="$(cd "${ROOT}/../../manifests/sap" && pwd)"

echo "== enable autocreate-cluster-domain-claims =="
${KUBECTL} get configmap config-network -n knative-serving -o name >/dev/null 2>&1 || {
  echo "FAIL: knative-serving namespace missing"
  exit 1
}
${KUBECTL} patch configmap config-network -n knative-serving --type merge \
  -p '{"data":{"autocreate-cluster-domain-claims":"true"}}' 2>/dev/null || \
  ${KUBECTL} patch configmap config-network -n knative-serving --type merge \
  -p '{"data":{"autocreate-cluster-domain-claims":"Enabled"}}'

if [[ -f "${MANIFESTS}/knative-domain-claims.yaml" ]]; then
  echo "== apply ClusterDomainClaim(s) =="
  ${KUBECTL} apply -f "${MANIFESTS}/knative-domain-claims.yaml"
fi

echo "OK: Knative domain claims configured"
