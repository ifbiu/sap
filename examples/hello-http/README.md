# hello-http

端到端演示用最小 HTTP 应用：在 **8080** 监听（与 `Application.spec.port` 及 Knative 探针一致）。

| 文件 | 说明 |
|------|------|
| `main.go` | Go 实现（默认 `Dockerfile`） |
| `main.py` | Python 实现（`Dockerfile.python`） |
| `Dockerfile` | Go 镜像 |
| `Dockerfile.python` | Python 镜像 |

## 推送到 Git 仓库

```bash
make seed-hello-http
```

将 `GITLAB_HOST`、项目路径等按你的环境配置（见 `hack/seed-hello-http.sh`）。

## 本地试跑

```bash
go run main.go
curl -s localhost:8080/

PORT=8080 python3 main.py
```

## 在集群中部署

```bash
make apply-hello-http
make verify-first-app APP=hello-http
# 可选 scale-to-zero 验收：
SCALE_TEST=1 make verify-first-app APP=hello-http
```
