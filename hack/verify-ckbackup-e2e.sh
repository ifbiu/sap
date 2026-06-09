#!/usr/bin/env bash
# SAP v2 ckbackup async E2E entrypoint.
# Usage:
#   ./hack/verify-ckbackup-e2e.sh backup   # backup E2E
#   ./hack/verify-ckbackup-e2e.sh restore  # restore E2E
#   ./hack/verify-ckbackup-e2e.sh failure  # failure paths
#   ./hack/verify-ckbackup-e2e.sh all      # backup then restore (requires BACKUP_VERSION for restore)
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MODE="${1:-backup}"

case "${MODE}" in
  backup)
    exec "${ROOT}/hack/verify-ckbackup-backup-e2e.sh"
    ;;
  restore)
    exec "${ROOT}/hack/verify-ckbackup-restore-e2e.sh"
    ;;
  failure)
    exec "${ROOT}/hack/verify-ckbackup-failure-e2e.sh"
    ;;
  all)
    "${ROOT}/hack/verify-ckbackup-backup-e2e.sh"
    if [[ -z "${BACKUP_VERSION:-}" ]]; then
      echo "WARN: set BACKUP_VERSION from backup output before restore leg" >&2
      exit 1
    fi
    exec "${ROOT}/hack/verify-ckbackup-restore-e2e.sh"
    ;;
  *)
    echo "usage: $0 {backup|restore|failure|all}" >&2
    exit 1
    ;;
esac
