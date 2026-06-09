#!/usr/bin/env bash
# Project reconciler provisions NS + Quota + AppProject.
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
PROJECT="${1:-myteam}"
NS="sap-${PROJECT}"

echo "== Project status =="
${KUBECTL} get project "${PROJECT}" -o jsonpath='phase={.status.phase} namespace={.status.namespace}{"\n"}'

echo "== Namespace ${NS} =="
${KUBECTL} get ns "${NS}"

echo "== ResourceQuota =="
${KUBECTL} get resourcequota -n "${NS}"

echo "== Argo AppProject =="
${KUBECTL} get appproject "${NS}" -n argocd -o wide

echo "== verify passed =="
