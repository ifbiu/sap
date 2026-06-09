#!/usr/bin/env bash
# Console schedule pages: TypeScript + Vite build and manual browser checklist.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "== Schedule Console verify =="
(cd "${ROOT}/web" && npm run build)
echo "OK: schedule console routes compile"

echo ""
echo "== 浏览器验收（手动） =="
echo "1. 打开 console.candide.local，进入项目后侧边栏出现「定时任务」"
echo "2. /projects/<project>/schedules 可查看列表和上次执行状态"
echo "3. 新建定时任务支持独立 worker 镜像和继承应用镜像两种模式"
echo "4. 详情页支持编辑 cron / timezone / worker 镜像，并可打开日志"
echo "5. 删除后列表不再显示该任务"
