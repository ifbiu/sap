#!/usr/bin/env bash
# 集群内 Argo CD 访问 HTTP GitLab（:80 经 Istio，勿用 https://:443）
# 凭据：全局 repo-creds（匹配 gitlab.candide.local/*），非每项目一 Token
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
GITLAB_IP="${GITLAB_IP:-10.10.151.21}"
GITLAB_CREDS_URL="${GITLAB_CREDS_URL:-http://gitlab.candide.local/}"
DEPLOY_REPO_URL="${DEPLOY_REPO_URL:-http://gitlab.candide.local/sap/deploy.git}"
NS="argocd"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
"${ROOT}/configure-argocd-gitlab-dns.sh"

echo "==> 将 Argo Application repoURL 改为 HTTP"
for app in sap-myteam-demo sap-platform; do
  if ${KUBECTL} get application "${app}" -n "${NS}" >/dev/null 2>&1; then
    ${KUBECTL} patch application "${app}" -n "${NS}" --type=merge -p "$(cat <<EOF
{"spec":{"source":{"repoURL":"${DEPLOY_REPO_URL}"}}}
EOF
)"
    echo "    patched ${app} -> ${DEPLOY_REPO_URL}"
  fi
done

if [[ -n "${GITLAB_TOKEN:-}" ]]; then
  echo "==> 全局 GitLab 凭据 (repo-creds: ${GITLAB_CREDS_URL}*)"
  ${KUBECTL} create secret generic gitlab-repo-creds -n "${NS}" \
    --from-literal=url="${GITLAB_CREDS_URL}" \
    --from-literal=insecure=true \
    --from-literal=username=oauth2 \
    --from-literal=password="${GITLAB_TOKEN}" \
    --dry-run=client -o yaml | \
    ${KUBECTL} label -f - --local argocd.argoproj.io/secret-type=repo-creds -o yaml | \
    ${KUBECTL} apply -f -
  # 移除旧的单仓库 Secret，避免与 repo-creds 重复
  ${KUBECTL} delete secret repo-sap-deploy -n "${NS}" --ignore-not-found
else
  echo "    跳过 repo-creds（设置 GITLAB_TOKEN 可一次配置全站 GitLab 仓库）"
fi

echo "==> 刷新 repo-server"
${KUBECTL} rollout restart deployment/argocd-repo-server -n "${NS}" 2>/dev/null || true
${KUBECTL} rollout status deployment/argocd-repo-server -n "${NS}" --timeout=120s
echo "完成。见 deploy/docs/ARGO_REPOSITORY.md（Group/PAT Token，非每项目）"
