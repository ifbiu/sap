#!/usr/bin/env bash
# curl 200 + optional scale-to-zero cold start.
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
NS="${NS:-sap-myteam}"
PROJECT="${PROJECT:-myteam}"
APP="${APP:-hello-http}"
ARGO_APP="${ARGO_APP:-sap-${PROJECT}-${APP}}"
URL="${URL:-}"
ROUTE_HOST="${ROUTE_HOST:-${APP}.${PROJECT}.candide.local}"
SCALE_TEST="${SCALE_TEST:-0}"
IDLE_WAIT="${IDLE_WAIT:-330}"
BUILD_TIMEOUT="${BUILD_TIMEOUT:-900}"
KSVC_WAIT="${KSVC_WAIT:-600}"
CURL_HOST="${CURL_HOST:-}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

resolve_url() {
  if [[ -n "${URL}" ]]; then
    return
  fi
  local ksvc_url
  ksvc_url=$(${KUBECTL} get ksvc "${APP}" -n "${NS}" -o jsonpath='{.status.url}' 2>/dev/null || true)
  if [[ -n "${ksvc_url}" ]]; then
    URL="${ksvc_url}"
    return
  fi
  URL="http://${ROUTE_HOST}"
}

ingress_ip() {
  local ip
  ip=$(${KUBECTL} get svc -n istio-system istio-ingressgateway -o jsonpath='{.status.loadBalancer.ingress[0].ip}' 2>/dev/null || true)
  if [[ -z "${ip}" ]]; then
    ip=$(${KUBECTL} get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}' 2>/dev/null || true)
  fi
  echo "${ip}"
}

curl_app() {
  local host path extra=()
  if [[ -n "${CURL_HOST}" ]]; then
    curl -sf -H "Host: ${CURL_HOST}" "${URL}"
    return
  fi
  if curl -sf "${URL}"; then
    return 0
  fi
  # Fallback when candide.local DNS is not installed yet: resolve via Ingress IP.
  host=$(echo "${URL}" | sed -e 's|https\?://||' -e 's|/.*||')
  path=$(echo "${URL}" | sed -e 's|https\?://[^/]*||')
  [[ -z "${path}" ]] && path=/
  local ip
  ip=$(ingress_ip)
  if [[ -n "${ip}" && -n "${host}" ]]; then
    echo "  (fallback curl --resolve ${host}:80:${ip})" >&2
    curl -sf --resolve "${host}:80:${ip}" "http://${host}${path}"
    return
  fi
  curl -sf "${URL}"
}

wait_ksvc_ready() {
  local end=$((SECONDS + KSVC_WAIT))
  while (( SECONDS < end )); do
    KSVC_READY=$(${KUBECTL} get ksvc "${APP}" -n "${NS}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || true)
    if [[ "${KSVC_READY}" == "True" ]]; then
      return 0
    fi
    echo "  ksvc ready=${KSVC_READY:-Unknown} (${SECONDS}s)"
    sleep 10
  done
  return 1
}

echo "== Knative domain claims (route.hosts) =="
"${ROOT}/hack/ensure-knative-domain-claims.sh"

echo "== prerequisites: Application ${APP} =="
${KUBECTL} get sapapp "${APP}" -n "${NS}" >/dev/null 2>&1 || {
  echo "FAIL: Application ${APP} not found; run: make apply-hello-http"
  exit 1
}

echo "== Argo CD Application ${ARGO_APP} =="
if ! ${KUBECTL} get application "${ARGO_APP}" -n argocd >/dev/null 2>&1; then
  "${ROOT}/hack/install-argocd-app.sh" "${ARGO_APP}"
fi
${KUBECTL} patch application "${ARGO_APP}" -n argocd --type merge -p '{"operation":{"sync":{}}}' 2>/dev/null || true

resolve_url
echo "== verify: ${APP} @ ${URL} =="

PHASE=$(${KUBECTL} get sapapp "${APP}" -n "${NS}" -o jsonpath='{.status.phase}' 2>/dev/null || true)
KSVC_READY=$(${KUBECTL} get ksvc "${APP}" -n "${NS}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || true)
echo "phase=${PHASE} ksvc_ready=${KSVC_READY}"

if [[ "${USE_DEPLOY_REPO:-}" == "1" ]]; then
  echo "== build from deploy.git =="
  ${KUBECTL} patch sapapp "${APP}" -n "${NS}" --type=merge -p \
    '{"spec":{"source":{"gitUrl":"http://gitlab.candide.local/sap/deploy.git","branch":"main","dockerfile":"projects/myteam/apps/'"${APP}"'/Dockerfile","subPath":"./"}}}'
fi

BUILD_NAME=""
if [[ "${KSVC_READY}" != "True" ]]; then
  # Reuse latest Succeeded build if present
  LATEST_OK=$(${KUBECTL} get sapbuild -n "${NS}" -l sap.io/application="${APP}" \
    --sort-by=.metadata.creationTimestamp -o json 2>/dev/null \
    | python3 -c "import json,sys; d=json.load(sys.stdin); ok=[i for i in d.get('items',[]) if i.get('status',{}).get('phase')=='Succeeded']; print(ok[-1]['metadata']['name'] if ok else '')" 2>/dev/null || true)
  if [[ -z "${LATEST_OK}" ]]; then
    echo "== create Build =="
    BUILD_NAME="${APP}-first-$(date +%s)"
    NS="${NS}" "${ROOT}/hack/install-tekton-pipeline.sh" >/dev/null
    NS="${NS}" "${ROOT}/hack/setup-build-secrets.sh" >/dev/null
    cat <<EOF | ${KUBECTL} apply -f -
apiVersion: sap.ifbiu.com/v1alpha1
kind: Build
metadata:
  name: ${BUILD_NAME}
  namespace: ${NS}
  labels:
    sap.io/project: ${PROJECT}
    sap.io/application: ${APP}
spec:
  application: ${APP}
  gitRevision: main
  pipelineRef: sap-build-standard
EOF
    end=$((SECONDS + BUILD_TIMEOUT))
    while (( SECONDS < end )); do
      phase=$(${KUBECTL} get sapbuild "${BUILD_NAME}" -n "${NS}" -o jsonpath='{.status.phase}' 2>/dev/null || true)
      echo "  build phase=${phase}"
      [[ "${phase}" == "Succeeded" ]] && break
      [[ "${phase}" == "Failed" ]] && exit 1
      sleep 15
    done
  else
    BUILD_NAME="${LATEST_OK}"
    echo "== reuse Succeeded build ${BUILD_NAME} =="
  fi

  GITOPS=$(${KUBECTL} get sapbuild "${BUILD_NAME}" -n "${NS}" -o jsonpath='{.metadata.annotations.sap\.io/artifact-gitops-commit}' 2>/dev/null || true)
  if [[ -z "${GITOPS}" ]] && [[ -f "${HOME}/Env/deploy/projects/${PROJECT}/apps/${APP}/knative.yaml" ]]; then
    echo "== promote build image to deploy (artifact gitops fallback) =="
    APP="${APP}" PROJECT="${PROJECT}" NS="${NS}" BUILD="${BUILD_NAME}" \
      "${ROOT}/hack/promote-build-to-deploy.sh" || true
    ${KUBECTL} patch application "${ARGO_APP}" -n argocd --type merge -p '{"operation":{"sync":{}}}' 2>/dev/null || true
  fi

  echo "== wait ksvc Ready (timeout ${KSVC_WAIT}s) =="
  if ! wait_ksvc_ready; then
    echo "FAIL: Knative Service not Ready"
    ${KUBECTL} get revision -n "${NS}" -l serving.knative.dev/service="${APP}" 2>/dev/null || true
    ${KUBECTL} describe revision -n "${NS}" -l serving.knative.dev/service="${APP}" 2>/dev/null | tail -25 || true
    exit 1
  fi
  KSVC_READY=True
fi

if [[ "${KSVC_READY}" != "True" ]]; then
  echo "FAIL: Knative Service not Ready"
  exit 1
fi

resolve_url

echo "== curl (warm) =="
body=$(curl_app)
echo "${body}"
echo "OK: HTTP 200"

if [[ "${SCALE_TEST}" != "1" ]]; then
  echo "== verify done (set SCALE_TEST=1 for scale-to-zero) =="
  exit 0
fi

echo "== scale-to-zero: idle ${IDLE_WAIT}s =="
sleep "${IDLE_WAIT}"
ACTUAL=$(${KUBECTL} get revision -n "${NS}" -l serving.knative.dev/service="${APP}" \
  --sort-by=.metadata.creationTimestamp -o jsonpath='{.items[-1].status.actualReplicas}' 2>/dev/null || echo "")
PODS=$(${KUBECTL} get pods -n "${NS}" -l serving.knative.dev/service="${APP}" --no-headers 2>/dev/null | wc -l | tr -d ' ')
echo "revision actualReplicas=${ACTUAL} user pods=${PODS}"
if [[ "${ACTUAL}" != "0" && "${PODS}" != "0" ]]; then
  echo "WARN: not scaled to zero yet (minScale=0; may need more idle time)"
fi

echo "== curl (cold start) =="
body=$(curl_app)
echo "${body}"
echo "OK: cold start HTTP 200"
echo "== verify done =="
