# Controller

| 路径 | 说明 |
|------|------|
| `manager.go` | controller-runtime Manager 与 leader election |
| `reconciler/` | Application、Build、Schedule、Project、Operation 等协调逻辑 |
| `runtime/` | RuntimeSpec、Mapper、Renderer（CR → 集群清单） |
| `webhook/` | Admission 校验与默认值 |
| `gitops/` | 渲染结果写入 GitOps 仓库 |
| `build/` | Build CR → Tekton PipelineRun |

## 本地运行

```bash
make build-controller
KUBECONFIG=~/.kube/config ./bin/sap-controller-manager --leader-elect=false
```

集群部署需配置 GitOps 凭证、Webhook 证书等，见仓库 `hack/` 脚本与您的部署清单。
