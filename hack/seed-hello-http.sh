#!/usr/bin/env bash
# Push examples/hello-http to GitLab for Tekton build.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GITLAB_HOST="${GITLAB_HOST:-gitlab.candide.local}"
GITLAB_PROJECT="${GITLAB_PROJECT:-myteam/hello-http}"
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
cp -a "${ROOT}/examples/hello-http/." "${WORKDIR}/"
cd "${WORKDIR}"
git init -b main
git config user.email "sap@candide.local"
git config user.name "sap"
git add .
git commit -m "sap: hello-http example"
AUTH_URL="http://oauth2:${GITLAB_TOKEN}@${GITLAB_HOST}/${GITLAB_PROJECT}.git"
git remote add origin "${AUTH_URL}"
if ! git push -u origin main --force 2>/dev/null; then
  echo "FAIL: push to ${GIT_URL}"
  echo "  Create an empty GitLab project '${GITLAB_PROJECT}' first, then re-run make seed-hello-http"
  echo "  Or use deploy repo: copy examples/hello-http to deploy/projects/myteam/apps/hello-http/ and"
  echo "  USE_DEPLOY_REPO=1 make verify-first-app APP=hello-http"
  exit 1
fi
echo "OK: pushed hello-http to ${GIT_URL}"
