#!/usr/bin/env bash
# console shell + login  — API + build check.
set -euo pipefail

API_BASE="${API_BASE:-http://127.0.0.1:8080}"
WEB_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../web" && pwd)"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "== verify =="

echo "== web build =="
(cd "${WEB_ROOT}" && npm run build)
echo "OK: tsc + vite build"

echo "== API health (simulates logged-in client) =="
curl -sf "${API_BASE}/health" | grep -q ok && echo "OK: GET /health"

echo "== API projects with Bearer =="
curl -sf -H "Authorization: Bearer dev-token" "${API_BASE}/api/v1/projects" \
  | python3 -c "import json,sys; json.load(sys.stdin); print('OK: GET /projects')"

echo ""
echo "== 浏览器验收（手动） =="
echo "1. make web-dev"
echo "2. 打开 http://localhost:5173/projects  → 应跳转 /login"
echo "3. 输入 dev-token 登录 → 进入 /projects 且列表可加载"
echo "4. 点击「退出登录」→ 再次访问 /projects 应回到 /login"
echo ""
echo "verify done (automated parts OK)"
