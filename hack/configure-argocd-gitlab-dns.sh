#!/usr/bin/env bash
# Backward-compatible entrypoint: configure cluster DNS for gitlab.candide.local.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

bash "${ROOT}/install-candide-dns.sh"

if "${KUBECTL:-kubectl}" get deployment argocd-repo-server -n argocd >/dev/null 2>&1; then
  "${KUBECTL:-kubectl}" rollout restart deployment/argocd-repo-server -n argocd
  "${KUBECTL:-kubectl}" rollout status deployment/argocd-repo-server -n argocd --timeout=120s
fi
