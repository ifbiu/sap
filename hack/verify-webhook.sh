#!/usr/bin/env bash
# Knative deny for tenant, host conflict deny.
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
NS="sap-myteam"
TENANT_SA="sap-tenant-test"

echo "== check webhook endpoints =="
if ! ${KUBECTL} get endpoints sap-webhook -n sap-system -o jsonpath='{.subsets[0].addresses[0].ip}' 2>/dev/null | grep -q .; then
  echo "WARN: sap-webhook has no endpoints. Ensure sap-controller-manager Pod is Running"
  echo "      or run controller locally and patch Service (see manifests/sap/INSTALL.md)"
  exit 1
fi

echo "== ensure tenant service account =="
${KUBECTL} get ns "${NS}" >/dev/null 2>&1 || ${KUBECTL} create ns "${NS}"
${KUBECTL} -n "${NS}" create serviceaccount "${TENANT_SA}" --dry-run=client -o yaml | ${KUBECTL} apply -f -

TMP="$(mktemp -d)"
trap 'rm -rf "${TMP}"' EXIT

cat >"${TMP}/knative-svc.yaml" <<'EOF'
apiVersion: serving.knative.dev/v1
kind: Service
metadata:
  name: tenant-bypass
  namespace: sap-myteam
spec:
  template:
    spec:
      containers:
        - image: ghcr.io/knative/helloworld-go:latest
EOF

echo "== tenant Knative Service should be Denied =="
if ${KUBECTL} -n "${NS}" --as="system:serviceaccount:${NS}:${TENANT_SA}" apply -f "${TMP}/knative-svc.yaml" 2>"${TMP}/err.txt"; then
  echo "FAIL: expected admission denial"
  exit 1
fi
grep -qiE 'denied|not allowed|forbidden|failed calling webhook' "${TMP}/err.txt" || {
  cat "${TMP}/err.txt"
  echo "FAIL: unexpected error message"
  exit 1
}
echo "OK: tenant denied"

echo "== duplicate route.hosts should be Denied =="
HOST="conflict-test.candide.local"
cat >"${TMP}/app1.yaml" <<EOF
apiVersion: sap.ifbiu.com/v1alpha1
kind: Application
metadata:
  name: conflict-a
  namespace: ${NS}
spec:
  project: myteam
  runtime: http
  source:
    gitUrl: https://example.com/a.git
  route:
    hosts: ["${HOST}"]
EOF
cat >"${TMP}/app2.yaml" <<EOF
apiVersion: sap.ifbiu.com/v1alpha1
kind: Application
metadata:
  name: conflict-b
  namespace: ${NS}
spec:
  project: myteam
  runtime: http
  source:
    gitUrl: https://example.com/b.git
  route:
    hosts: ["${HOST}"]
EOF

${KUBECTL} apply -f "${TMP}/app1.yaml"
if ${KUBECTL} apply -f "${TMP}/app2.yaml" 2>"${TMP}/err2.txt"; then
  echo "FAIL: expected host conflict denial"
  ${KUBECTL} delete -f "${TMP}/app2.yaml" --ignore-not-found
  exit 1
fi
grep -qi 'spec.route.hosts' "${TMP}/err2.txt" || {
  cat "${TMP}/err2.txt"
  echo "FAIL: expected field path in denial message"
  exit 1
}
echo "OK: host conflict denied"

${KUBECTL} delete -f "${TMP}/app1.yaml" --ignore-not-found
echo "== webhook verify passed =="
