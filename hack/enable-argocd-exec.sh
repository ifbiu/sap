#!/usr/bin/env bash
# Enable Argo CD web-based terminal (exec) + server RBAC + admin exec policy.
# https://argo-cd.readthedocs.io/en/stable/operator-manual/web_based_terminal/
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
NS="${ARGOCD_NS:-argocd}"

echo "==> argocd-cm: exec.enabled=true"
${KUBECTL} patch configmap argocd-cm -n "${NS}" --type merge \
  -p '{"data":{"exec.enabled":"true"}}'

echo "==> argocd-server ClusterRole: pods + pods/exec (get/list/create)"
PATCH_RULE='{"apiGroups":[""],"resources":["pods","pods/log"],"verbs":["get","list"]}'
PATCH_EXEC='{"apiGroups":[""],"resources":["pods/exec"],"verbs":["create"]}'
if ${KUBECTL} get clusterrole argocd-server >/dev/null 2>&1; then
  ${KUBECTL} patch clusterrole argocd-server --type=json -p="[
    {\"op\":\"add\",\"path\":\"/rules/-\",\"value\":${PATCH_RULE}},
    {\"op\":\"add\",\"path\":\"/rules/-\",\"value\":${PATCH_EXEC}}
  ]" 2>/dev/null || echo "    (cluster rules may already exist)"
fi
if ${KUBECTL} get role argocd-server -n "${NS}" >/dev/null 2>&1; then
  ${KUBECTL} patch role argocd-server -n "${NS}" --type=json -p="[
    {\"op\":\"add\",\"path\":\"/rules/-\",\"value\":${PATCH_RULE}},
    {\"op\":\"add\",\"path\":\"/rules/-\",\"value\":${PATCH_EXEC}}
  ]" 2>/dev/null || echo "    (namespaced rules may already exist)"
fi

echo "==> argocd-rbac-cm: admin exec/create + policy.default"
POLICY=$(${KUBECTL} get configmap argocd-rbac-cm -n "${NS}" -o jsonpath='{.data.policy\.csv}' 2>/dev/null || true)
if [[ "${POLICY}" != *"exec, create"* ]]; then
  if [[ -n "${POLICY}" ]]; then
    POLICY="${POLICY}"$'\n'
  fi
  POLICY="${POLICY}p, role:admin, exec, create, */*, allow"
  ${KUBECTL} patch configmap argocd-rbac-cm -n "${NS}" --type merge \
    -p "$(python3 -c "import json,sys; print(json.dumps({'data':{'policy.csv':sys.argv[1],'policy.default':'role:admin'}}))" "${POLICY}")"
else
  ${KUBECTL} patch configmap argocd-rbac-cm -n "${NS}" --type merge \
    -p '{"data":{"policy.default":"role:admin"}}' 2>/dev/null || true
fi

echo "==> restart argocd-server"
${KUBECTL} rollout restart deployment/argocd-server -n "${NS}"
${KUBECTL} rollout status deployment/argocd-server -n "${NS}" --timeout=120s

echo "OK: Argo CD exec enabled. UI: Pod 资源 → Terminal 图标（需 applications 权限 + exec/create）"
