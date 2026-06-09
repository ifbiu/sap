#!/usr/bin/env bash
# Push examples/myapp to GitLab (required for myapp Build on private GitLab).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GITLAB_HOST="${GITLAB_HOST:-gitlab.candide.local}"
GITLAB_PROJECT="${GITLAB_PROJECT:-myteam/myapp}"
GIT_URL="http://${GITLAB_HOST}/${GITLAB_PROJECT}.git"

if [[ -z "${GITLAB_TOKEN:-}" ]] && command -v kubectl >/dev/null; then
  GITLAB_TOKEN=$(kubectl get secret gitlab-repo-creds -n argocd -o jsonpath='{.data.password}' 2>/dev/null | base64 -d || true)
fi
if [[ -z "${GITLAB_TOKEN:-}" ]]; then
  echo "Set GITLAB_TOKEN or configure argocd/gitlab-repo-creds"
  exit 1
fi

WORKDIR="$(mktemp -d)"
trap 'rm -rf "${WORKDIR}"' EXIT
cp -a "${ROOT}/examples/myapp/." "${WORKDIR}/"
cd "${WORKDIR}"
git init -b main
git config user.email "sap@candide.local"
git config user.name "sap"
git add .
git commit -m "sap: myapp build example"
AUTH_URL="http://oauth2:${GITLAB_TOKEN}@${GITLAB_HOST}/${GITLAB_PROJECT}.git"
git remote add origin "${AUTH_URL}"
git push -u origin main --force
echo "OK: pushed example app to ${GIT_URL}"
