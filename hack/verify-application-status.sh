#!/usr/bin/env bash
# Application status ready/synced/phase/url from Knative + Argo CD.
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
APP_NS="${APP_NS:-sap-myteam}"
APP_NAME="${APP_NAME:-myapp}"
ARGO_APP="${ARGO_APP:-sap-myteam-${APP_NAME}}"

echo "== SAP Application status =="
${KUBECTL} get sapapp "${APP_NAME}" -n "${APP_NS}" -o jsonpath='phase={.status.phase} ready={.status.ready} synced={.status.synced} url={.status.url}{"\n"}'

echo "== Knative Service =="
KSVC_URL=$(${KUBECTL} get ksvc "${APP_NAME}" -n "${APP_NS}" -o jsonpath='{.status.url}' 2>/dev/null || true)
KSVC_READY=$(${KUBECTL} get ksvc "${APP_NAME}" -n "${APP_NS}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || true)
echo "ksvc url=${KSVC_URL} ready=${KSVC_READY}"

echo "== Argo CD Application =="
ARGO_SYNC=$(${KUBECTL} get application.argoproj.io "${ARGO_APP}" -n argocd -o jsonpath='{.status.sync.status}' 2>/dev/null || true)
echo "argo ${ARGO_APP} sync=${ARGO_SYNC}"

PHASE=$(${KUBECTL} get sapapp "${APP_NAME}" -n "${APP_NS}" -o jsonpath='{.status.phase}')
READY=$(${KUBECTL} get sapapp "${APP_NAME}" -n "${APP_NS}" -o jsonpath='{.status.ready}')
SYNCED=$(${KUBECTL} get sapapp "${APP_NAME}" -n "${APP_NS}" -o jsonpath='{.status.synced}')
SAP_URL=$(${KUBECTL} get sapapp "${APP_NAME}" -n "${APP_NS}" -o jsonpath='{.status.url}')

if [[ "${KSVC_READY}" == "True" && "${READY}" != "true" ]]; then
  echo "WARN: Knative Ready but Application.status.ready=false (wait for reconcile)"
fi
if [[ "${ARGO_SYNC}" == "Synced" && "${SYNCED}" != "true" ]]; then
  echo "WARN: Argo Synced but Application.status.synced=false (wait for reconcile)"
fi
if [[ "${PHASE}" == "Active" && "${READY}" == "true" && "${SYNCED}" == "true" ]]; then
  echo "OK: phase=Active with ready and synced"
fi
if [[ -n "${KSVC_URL}" && -n "${SAP_URL}" && "${KSVC_URL}" == "${SAP_URL}" ]]; then
  echo "OK: status.url matches ksvc URL"
elif [[ -n "${SAP_URL}" ]]; then
  echo "INFO: status.url=${SAP_URL} ksvc=${KSVC_URL}"
fi

echo "== verify done =="
