#!/usr/bin/env bash
# Generate TLS materials for sap admission webhooks (dev / bare-metal clusters).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="${ROOT}/config/webhook/certs"
SECRET_NAME="sap-webhook-server-cert"
NAMESPACE="sap-system"
SERVICE="sap-webhook"

mkdir -p "${OUT}"

openssl genrsa -out "${OUT}/ca.key" 4096
openssl req -x509 -new -nodes -key "${OUT}/ca.key" -sha256 -days 3650 \
  -subj "/CN=sap-webhook-ca" -out "${OUT}/ca.crt"

cat >"${OUT}/server.cnf" <<EOF
[req]
distinguished_name = req_distinguished_name
req_extensions = v3_req
prompt = no
[req_distinguished_name]
CN = ${SERVICE}.${NAMESPACE}.svc
[v3_req]
keyUsage = critical, digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth
subjectAltName = @alt_names
[alt_names]
DNS.1 = ${SERVICE}
DNS.2 = ${SERVICE}.${NAMESPACE}
DNS.3 = ${SERVICE}.${NAMESPACE}.svc
DNS.4 = ${SERVICE}.${NAMESPACE}.svc.cluster.local
EOF

openssl genrsa -out "${OUT}/tls.key" 2048
openssl req -new -key "${OUT}/tls.key" -out "${OUT}/tls.csr" -config "${OUT}/server.cnf"
openssl x509 -req -in "${OUT}/tls.csr" -CA "${OUT}/ca.crt" -CAkey "${OUT}/ca.key" \
  -CAcreateserial -out "${OUT}/tls.crt" -days 825 -sha256 -extensions v3_req -extfile "${OUT}/server.cnf"

CA_BUNDLE="$(base64 -w0 <"${OUT}/ca.crt" 2>/dev/null || base64 <"${OUT}/ca.crt" | tr -d '\n')"
export CA_BUNDLE

# Patch webhook configs with caBundle.
for f in "${ROOT}/config/webhook/validating-webhook-configuration.yaml" \
  "${ROOT}/config/webhook/mutating-webhook-configuration.yaml"; do
  sed "s|CA_BUNDLE_PLACEHOLDER|${CA_BUNDLE}|g" "${f}.in" >"${f}"
done

echo "certs written to ${OUT}"
echo "webhook manifests generated (caBundle embedded)"
echo ""
echo "Apply secret + webhooks:"
echo "  kubectl -n ${NAMESPACE} create secret tls ${SECRET_NAME} \\"
echo "    --cert=${OUT}/tls.crt --key=${OUT}/tls.key --dry-run=client -o yaml | kubectl apply -f -"
echo "  kubectl apply -f ${ROOT}/config/webhook/validating-webhook-configuration.yaml"
echo "  kubectl apply -f ${ROOT}/config/webhook/mutating-webhook-configuration.yaml"
