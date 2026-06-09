# myapp 构建示例

将本目录推送到 `Application.spec.source.gitUrl` 所指向的 Git 仓库后，创建 `Build` CR 触发 Tekton 流水线。

```bash
# 在 Git 中创建对应仓库并推送本目录后：
make verify-build APP=myapp
```

镜像通常推送到 `<registry>/sap-<project>/<app>:<revision>`（registry 由集群 Harbor 配置决定，见 `internal/k8s/harbor.go`）。
