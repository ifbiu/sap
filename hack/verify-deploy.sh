#!/usr/bin/env bash
# Argo apps healthy + demo Knative Service in sap-myteam.
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
APP_DEMO="${APP_DEMO:-sap-myteam-demo}"
NS="sap-myteam"
KSVC="demo"
GATEWAY_IP="${GATEWAY_IP:-10.10.151.21}"

echo "== Argo CD Applications =="
${KUBECTL} get application -n argocd sap-platform "${APP_DEMO}" 2>/dev/null || {
  echo "FAIL: Argo Applications not found. Run: make install-argocd-apps"
  exit 1
}

for app in sap-platform "${APP_DEMO}"; do
  health="$(${KUBECTL} get application -n argocd "${app}" -o jsonpath='{.status.health.status}' 2>/dev/null || echo Unknown)"
  sync="$(${KUBECTL} get application -n argocd "${app}" -o jsonpath='{.status.sync.status}' 2>/dev/null || echo Unknown)"
  echo "  ${app}: health=${health} sync=${sync}"
  if [[ "${sync}" != "Synced" ]]; then
    echo "WARN: ${app} not Synced — check repo secret and git push (deploy/docs/ARGO_REPOSITORY.md)"
  fi
done

echo "== Knative Service ${KSVC} in ${NS} =="
if ! ${KUBECTL} get ksvc "${KSVC}" -n "${NS}" >/dev/null 2>&1; then
  echo "FAIL: ksvc/${KSVC} not found. Sync Argo app: kubectl -n argocd patch application ${APP_DEMO} --type merge -p '{\"operation\":{\"initiatedBy\":{\"username\":\"verify\"},\"sync\":{}}}'"
  echo "  Or: argocd app sync ${APP_DEMO}"
  exit 1
fi
${KUBECTL} get ksvc "${KSVC}" -n "${NS}"

URL="$(${KUBECTL} get ksvc "${KSVC}" -n "${NS}" -o jsonpath='{.status.url}' 2>/dev/null || true)"
echo "Knative URL: ${URL:-<pending>}"

HOST="${KSVC}.${NS}.candide.local"
echo "== HTTP check Host: ${HOST} =="
code="$(curl -s -o /dev/null -w "%{http_code}" -H "Host: ${HOST}" "http://${GATEWAY_IP}/" --connect-timeout 5 || echo "000")"
echo "curl http://${GATEWAY_IP}/ (Host: ${HOST}) => ${code}"
if [[ "${code}" == "200" || "${code}" == "503" ]]; then
  echo "OK: gateway reachable (503 may mean revision starting)"
else
  echo "WARN: expected 200/503, got ${code} — confirm *.candide.local DNS and Knative domain config"
fi

echo "== verify passed =="
