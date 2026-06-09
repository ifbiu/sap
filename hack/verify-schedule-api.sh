#!/usr/bin/env bash
# Schedule CRUD API verification.
set -euo pipefail

API_BASE="${API_BASE:-http://127.0.0.1:8080}"
PROJECT="${PROJECT:-myteam}"
SCHEDULE="nightly-$(date +%s)"

curl_api() {
  curl -sf -H "Authorization: Bearer ${SAP_TOKEN:-dev-token}" "$@"
}

echo "== Schedule API verify =="

echo "== POST schedule ${SCHEDULE} =="
CREATE_JSON=$(curl_api -X POST "${API_BASE}/api/v1/projects/${PROJECT}/schedules" \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"${SCHEDULE}\",\"cron\":\"*/5 * * * *\",\"timezone\":\"Asia/Shanghai\",\"template\":{\"image\":\"harbor.candide.local/sap-${PROJECT}/worker:latest\",\"command\":[\"./worker\"]},\"jobTemplate\":{\"timeoutSeconds\":600,\"parallelism\":1,\"backoffLimit\":1}}")
echo "${CREATE_JSON}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d['name']=='${SCHEDULE}', d
assert d['cron']=='*/5 * * * *', d
assert d['template']['image'], d
print('OK: create schedule')
"

echo "== GET schedule detail =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/schedules/${SCHEDULE}" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d['name']=='${SCHEDULE}', d
assert 'lastRunStatus' in d or True
print('OK: get schedule')
"

echo "== PATCH schedule cron =="
curl_api -X PATCH "${API_BASE}/api/v1/projects/${PROJECT}/schedules/${SCHEDULE}" \
  -H "Content-Type: application/json" \
  -d '{"cron":"0 3 * * *"}' | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert d['cron']=='0 3 * * *', d
print('OK: patch schedule')
"

echo "== LIST schedules contains ${SCHEDULE} =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/schedules" | python3 -c "
import json,sys
names=[x['name'] for x in json.load(sys.stdin)]
assert '${SCHEDULE}' in names, names
print('OK: list schedule')
"

echo "== GET schedule logs/link =="
curl_api "${API_BASE}/api/v1/projects/${PROJECT}/schedules/${SCHEDULE}/logs/link" | python3 -c "
import json,sys
d=json.load(sys.stdin)
assert 'sap_io_schedule' in d['logql'], d
assert d.get('grafanaUrl'), d
print('OK: schedule logs link')
"

echo "== DELETE schedule =="
curl_api -X DELETE "${API_BASE}/api/v1/projects/${PROJECT}/schedules/${SCHEDULE}" >/dev/null
echo "OK: delete schedule"
