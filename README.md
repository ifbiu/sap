# SAP — Serverless Application Platform

在 Kubernetes 上运行的 Serverless 应用平台：通过 CRD 与 Controller 管理项目、HTTP 应用、构建、定时任务与异步操作；提供 REST API 与 React 控制台。

## 架构概览

| 组件 | 路径 | 职责 |
|------|------|------|
| API Server | `cmd/sap-api-server` | 用户面 REST API，Console 后端 |
| Controller | `cmd/sap-controller-manager` | 协调 SAP CR，驱动 GitOps / Tekton / 状态观测 |
| Console | `web/` | React（Vite）管理界面 |
| CRD / 示例 | `config/crd`, `config/samples` | API 定义与样例资源 |
| OpenAPI | `api/openapi.yaml` | HTTP API 规范 |

控制面通常与 **GitOps 部署仓库**（存放渲染后的 Knative / CronJob 等清单）、**Harbor**、**GitLab**、**Tekton**、**Argo CD**、**Knative** 等一起部署；本仓库为平台实现代码。

## 前置条件

- Go 1.22+（推荐与 `go.mod` 一致）
- Node.js 18+（构建 Console）
- 本地开发：`kubectl` + 可访问的集群（安装 CRD 后）
- 完整集群能力：见 `Makefile` 中的 `verify-*` 目标与 `hack/` 脚本

## 快速开始

### 安装 CRD

```bash
make install-crds
kubectl get crd | grep sap.ifbiu.com
```

可选验收：`make verify-crd`

### 构建与运行 API

```bash
make tidy
make build
make run-api
# 默认 :8080，可用 ADDR=:9090 覆盖
```

```bash
export KUBECONFIG=~/.kube/config
curl -s http://localhost:8080/health
curl -s http://localhost:8080/api/v1/projects
```

### 开发 Console

```bash
make web-install   # 首次
make web-dev       # http://localhost:5173 ，/api 与 /health 代理到 :8080
```

登录页输入任意 Token（开发模式）；请求会携带 `Authorization: Bearer`。

生产构建并嵌入 API 二进制：

```bash
make web-build-embed   # 等价于 web-build + 拷贝到 internal/server/console-dist
```

### 本地 Controller

```bash
make run-controller-local
```

集群部署需配置 GitOps 凭证等，参见 `hack/sync-gitops-credentials.sh` 与部署清单（由你的环境提供）。

## 常用 Make 目标

| 命令 | 说明 |
|------|------|
| `make build` | 编译 api-server、controller-manager、CLI |
| `make test` | Go 单元测试 |
| `make generate` | 生成 deepcopy 等代码 |
| `make run-api` | 运行 API（含 embed 的前端） |
| `make web-dev` | 前端开发服务器 |
| `make install-crds` | 安装 CRD |
| `make install-webhook` | 生成证书并安装 Admission Webhook |
| `make run-controller-local` | 本地 Controller（无 leader election） |
| `make build-cli` | 构建 `sap` CLI |

更多验收脚本：`make verify-application`、`make verify-build`、`make verify-first-app` 等（需已配置的集群与周边组件）。

## 示例应用

| 目录 | 说明 |
|------|------|
| `examples/hello-http` | 最小 HTTP 演示（端口 8080） |
| `examples/myapp` | Tekton 构建示例 |

```bash
make seed-hello-http    # 需配置 GitLab
make apply-hello-http
make verify-first-app APP=hello-http
```

## API 与 CLI

- OpenAPI：`api/openapi.yaml`
- CLI：`make build-cli`，通过 `SAP_API_URL` 指向 API 地址

主要资源：`Project`、`Application`、`Build`、`Schedule`、`Function`、`AsyncOperation` 等（`api/v1alpha1`）。

## 配置说明（节选）

运行时可通过环境变量覆盖默认值（具体见各 `internal/*` 包与部署 YAML）：

| 变量 | 用途 |
|------|------|
| `KUBECONFIG` | API / Controller 访问集群 |
| `SAP_GITOPS_*` | GitOps 仓库 URL、本地路径、凭证 |
| `SAP_GITLAB_TOKEN` | GitLab 仓库列表与部署前校验 |
| `SAP_GRAFANA_URL` / `SAP_LOKI_QUERY_URL` 等 | 可观测性外链（见 `internal/observability`） |

镜像仓库、Git 主机、控制台域名等在代码中有示例默认值，生产环境请通过部署配置替换。

## 设计原则

- **API 只操作 SAP CR**，不直接调用 Tekton / Argo / Git 写集群外资源
- **Controller** 负责协调、渲染 GitOps 清单、触发构建与状态回写
- **Console** 仅请求 API Server，不直连 Kubernetes

