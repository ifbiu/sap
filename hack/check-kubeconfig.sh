#!/usr/bin/env bash
# Ensure kubectl talks to k3s API (JSON), not an HTTP site (HTML).
set -euo pipefail

try_api() {
  local cfg="$1"
  [[ -f "${cfg}" ]] || return 1
  kubectl --kubeconfig="${cfg}" get --raw /version 2>/dev/null | head -c 1 | grep -q '{'
}

pick_config() {
  local c
  for c in \
    "${KUBECONFIG:-}" \
    "${HOME}/.kube/kubecm.config" \
    "/etc/rancher/k3s/k3s.yaml" \
    "${HOME}/.kube/config"; do
    [[ -n "${c}" ]] || continue
    if try_api "${c}"; then
      echo "${c}"
      return 0
    fi
  done
  return 1
}

if cfg="$(pick_config)"; then
  export KUBECONFIG="${cfg}"
  echo "KUBECONFIG=${KUBECONFIG}"
  exit 0
fi

cat >&2 <<'EOF'
ERROR: 无法连接 Kubernetes API（kubectl 收到 HTML 而非 JSON）。

常见原因：export KUBECONFIG=~/.kube/config 但该文件不存在。

请改用其一后重试：
  export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
  export KUBECONFIG=~/.kube/kubecm.config

或创建软链：
  mkdir -p ~/.kube
  ln -sf /etc/rancher/k3s/k3s.yaml ~/.kube/config

验证：
  kubectl cluster-info
  kubectl get --raw /version | head
EOF
exit 1
