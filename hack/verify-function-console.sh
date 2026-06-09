#!/usr/bin/env bash
# Function Console compile smoke and browser checklist.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONSOLE_BASE="${CONSOLE_BASE:-http://console.candide.local}"
PROJECT="${PROJECT:-myteam}"

echo "== Function Console verify =="
(cd "${ROOT}/web" && npm run build)
echo "OK: function console routes compile"

echo ""
echo "== 浏览器验收（手动） =="
echo "1. 打开 ${CONSOLE_BASE}，进入项目 ${PROJECT}"
echo "2. 进入「函数计算」并点击「新建函数」"
echo "3. 创建 Python HTTP 函数，生成模板后打开 Web VSCode，能看到 handler.py / Dockerfile"
echo "4. 点击「保存源码」后能看到 snapshot / commit 信息"
echo "5. 点击「发布 HTTP 函数」，详情页显示 Building -> Active、URL、镜像、构建状态"
echo "6. 点击「查看运行日志」和「查看构建日志」，分别跳转 Grafana / Tekton"
echo "7. 创建 Worker 函数并发布，页面显示镜像和「定时触发」区域"
echo "8. 创建一次性触发后，Schedule 详情能看到 functionRef 和执行日志"
