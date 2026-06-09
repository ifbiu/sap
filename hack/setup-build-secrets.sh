#!/usr/bin/env bash
# Harbor push + optional git credentials for Tekton builds.
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
NS="${NS:-sap-myteam}"
HARBOR_SERVER="${HARBOR_SERVER:-harbor.candide.local}"
HARBOR_USER="${HARBOR_USER:-admin}"
HARBOR_PASSWORD="${HARBOR_PASSWORD:-Harbor12345}"

if [[ -z "${HARBOR_PASSWORD}" ]]; then
  echo "Set HARBOR_PASSWORD (default admin password in harbor.yml)"
  exit 1
fi

echo "==> harbor-push secret in ${NS}"
${KUBECTL} create secret docker-registry harbor-push \
  --docker-server="${HARBOR_SERVER}" \
  --docker-username="${HARBOR_USER}" \
  --docker-password="${HARBOR_PASSWORD}" \
  -n "${NS}" \
  --dry-run=client -o yaml | ${KUBECTL} apply -f -

if [[ -z "${GITLAB_TOKEN:-}" ]] && ${KUBECTL} get secret gitlab-repo-creds -n argocd >/dev/null 2>&1; then
  GITLAB_TOKEN=$(${KUBECTL} get secret gitlab-repo-creds -n argocd -o jsonpath='{.data.password}' | base64 -d)
fi
if [[ -n "${GITLAB_TOKEN:-}" ]]; then
  echo "==> gitlab-clone secret"
  ${KUBECTL} create secret generic gitlab-clone \
    -n "${NS}" \
    --from-literal=username=oauth2 \
    --from-literal=password="${GITLAB_TOKEN}" \
    --dry-run=client -o yaml | ${KUBECTL} apply -f -
else
  echo "WARN: no GITLAB_TOKEN — private GitLab clones will fail"
fi

if ! ${KUBECTL} get secret harbor-registry -n "${NS}" >/dev/null 2>&1; then
  if ${KUBECTL} get secret harbor-registry -n sap-system >/dev/null 2>&1; then
    echo "==> copy harbor-registry pull secret from sap-system"
    ${KUBECTL} get secret harbor-registry -n sap-system -o yaml | \
      sed "s/namespace: sap-system/namespace: ${NS}/" | \
      ${KUBECTL} apply -f -
  fi
fi

echo "OK: build secrets ready in ${NS}"
