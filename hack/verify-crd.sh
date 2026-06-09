#!/usr/bin/env bash
# schema rejects async runtime; schedule with applicationRef only is allowed.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NS="${SAP_VERIFY_NS:-sap-myteam}"

echo "==> Applying namespace (if missing)"
kubectl apply -f "$ROOT/config/samples/namespace.yaml" 2>/dev/null || true

echo "==> Expect Application runtime=async to FAIL"
if kubectl apply -f "$ROOT/config/samples/application_v1alpha1_invalid_async.yaml" 2>/dev/null; then
  echo "ERROR: async runtime should be rejected by CRD schema"
  kubectl delete application bad-async -n "$NS" --ignore-not-found
  exit 1
fi
echo "OK: async runtime rejected"

echo "==> Apply valid Project"
kubectl apply -f "$ROOT/config/samples/project_v1alpha1_myteam.yaml"

echo "==> Apply valid Application (http)"
kubectl apply -f "$ROOT/config/samples/application_v1alpha1_myapp.yaml"

echo "==> Apply Schedule with applicationRef only (no template.image)"
kubectl apply -f "$ROOT/config/samples/schedule_v1alpha1_applicationref_only.yaml"

echo "==> Apply Schedule with explicit worker template"
kubectl apply -f "$ROOT/config/samples/schedule_v1alpha1_worker.yaml"

echo "==> Apply Build"
kubectl apply -f "$ROOT/config/samples/build_v1alpha1_myapp.yaml"

echo "==> CRD resources"
kubectl get projects.sap.ifbiu.com 2>/dev/null || kubectl get projects
kubectl get application.sap.ifbiu.com -n "$NS"
kubectl get schedules -n "$NS"
kubectl get builds -n "$NS"

echo "==> verify: PASSED"
