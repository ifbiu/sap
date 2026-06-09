#!/usr/bin/env bash
# Initialize ~/Env/deploy as a git repo (first-time setup).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEPLOY_ROOT="$(cd "${ROOT}/../../deploy" && pwd)"
cd "${DEPLOY_ROOT}"

if [[ -d .git ]]; then
  echo "git repo already exists in ${DEPLOY_ROOT}"
else
  git init -b main
  echo "initialized git repo"
fi

git add -A
if git diff --cached --quiet; then
  echo "nothing to commit"
else
  git commit -m "chore: SAP deploy scaffold (step 0.7)"
  echo "committed scaffold"
fi

echo ""
echo "Next:"
echo "  git remote add origin http://gitlab.candide.local/sap/deploy.git"
echo "  git push -u origin main"
echo "  See deploy/docs/ARGO_REPOSITORY.md for Argo CD credentials"
