#!/usr/bin/env bash
# Function API smoke verification.
set -euo pipefail

API_BASE="${API_BASE:-http://console.candide.local}"
PROJECT="${PROJECT:-myteam}"
TOKEN="${SAP_TOKEN:-${TOKEN:-dev-token}}"
KUBECTL="${KUBECTL:-kubectl}"
RUN_ID="${RUN_ID:-$(date +%s)}"
FN="${FUNCTION:-step310-api-${RUN_ID}}"
NS="sap-${PROJECT}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

curl_api() {
  curl -sS --fail-with-body -H "Authorization: Bearer ${TOKEN}" "$@"
}

cleanup() {
  curl_api -X DELETE "${API_BASE}/api/v1/projects/${PROJECT}/functions/${FN}" >/dev/null 2>&1 || true
  if command -v "${KUBECTL}" >/dev/null 2>&1; then
    "${KUBECTL}" -n "${NS}" delete deploy,svc,cm -l "sap.io/function=${FN}" --ignore-not-found >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

echo "== Function API verify =="
echo "API_BASE=${API_BASE} PROJECT=${PROJECT} FUNCTION=${FN}"

echo "== create draft =="
curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/functions/drafts" \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"${FN}\",\"language\":\"python\",\"runtime\":\"http\"}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d['name']=='${FN}', d
assert d['phase']=='Draft', d
print('OK: draft created')
"

echo "== generate template =="
curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/functions/${FN}/generate" \
  -H "Content-Type: application/json" \
  -d '{"description":"SAP API smoke","overwrite":true}' | python3 -c "
import json,sys
d=json.load(sys.stdin)
paths=[f['path'] for f in d['files']]
assert 'handler.py' in paths, paths
assert 'Dockerfile' in paths, paths
print('OK: template generated')
"

echo "== start workspace =="
curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/functions/${FN}/workspace" \
  -H "Content-Type: application/json" -d '{}' | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d.get('editorUrl'), d
assert d.get('deployment'), d
assert d.get('service'), d
print('OK: workspace started')
"

echo "== save source fallback/snapshot =="
curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/functions/${FN}/save" \
  -H "Content-Type: application/json" \
  -d '{"message":"SAP API smoke save"}' | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d['function']=='${FN}', d
assert d.get('snapshotSHA'), d
assert d.get('files'), d
print('OK: source saved')
"

echo "== get function detail =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/functions/${FN}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d['name']=='${FN}', d
assert d['runtime']=='http', d
print('OK: function detail')
"

echo "== logs/build observability endpoints =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/functions/${FN}/logs/link" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert 'sap_io_application' in d['logql'], d
assert d.get('grafanaUrl'), d
print('OK: logs link')
"
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/functions/${FN}/builds" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert isinstance(d, list), d
print('OK: builds list')
"

echo "== console build smoke =="
(cd "${ROOT}/web" && npm run build >/dev/null)
echo "OK: Function API smoke done"
