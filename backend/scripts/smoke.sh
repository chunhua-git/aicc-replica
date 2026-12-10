#!/usr/bin/env bash
# Smoke test for the AICC replica backend.
# Walks: login -> create agent -> publish (poll) -> create task -> add number
#        -> batch add -> CSV import -> start -> poll records -> stat -> account.
#
# Prerequisites: PostgreSQL + Redis reachable (see README / docker-compose.yml).
#   Option A (local DB):  start postgres+redis, then run this script with the
#                         server already running, or let the script start it.
#   Option B (docker):    docker compose up -d   (from backend/)
#
# Usage:
#   BASE_URL=http://localhost:8080 ./scripts/smoke.sh            # server already running
#   ./scripts/smoke.sh --start-server                            # also start server
# Env: BASE_URL (default http://localhost:8080), DATABASE_URL, REDIS_URL, JWT_SECRET
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
START_SERVER=0
if [[ "${1:-}" == "--start-server" ]]; then START_SERVER=1; fi

need() { command -v "$1" >/dev/null 2>&1 || { echo "missing: $1" >&2; exit 1; }; }
need curl; need python3

SERVER_PID=""
cleanup() { [[ -n "$SERVER_PID" ]] && kill "$SERVER_PID" 2>/dev/null || true; }
trap cleanup EXIT

if [[ "$START_SERVER" == 1 ]]; then
  echo "== starting server =="
  export DATABASE_URL="${DATABASE_URL:-postgres://postgres:postgres@localhost:5432/aicc_replica?sslmode=disable}"
  export REDIS_URL="${REDIS_URL:-redis://localhost:6379/0}"
  export JWT_SECRET="${JWT_SECRET:-test-secret}"
  export PORT="${PORT:-8080}"
  (cd "$(dirname "$0")/.." && go run ./cmd/server > /tmp/aicc-smoke-server.log 2>&1) &
  SERVER_PID=$!
fi

echo "== wait for /healthz =="
for _ in $(seq 1 30); do
  if curl -fsS "$BASE_URL/healthz" >/dev/null 2>&1; then break; fi
  sleep 1
done
curl -fsS "$BASE_URL/healthz"; echo

jqget() { python3 -c "import sys,json; d=json.load(sys.stdin); print(d$1)"; }

echo "== 1. login (admin 13800000000 / Admin123456) =="
LOGIN=$(curl -fsS -X POST "$BASE_URL/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"phone":"13800000000","password":"Admin123456"}')
TOKEN=$(echo "$LOGIN" | jqget "['data']['token']")
echo "token: ${TOKEN:0:20}..."
AUTH=(-H "Authorization: Bearer $TOKEN")

echo "== 2. me =="
curl -fsS "${AUTH[@]}" "$BASE_URL/api/v1/auth/me"; echo

echo "== 3. create agent =="
AGENT=$(curl -fsS -X POST "${AUTH[@]}" "$BASE_URL/api/v1/agents" \
  -H 'Content-Type: application/json' \
  -d '{"name":"冒烟测试智能体","description":"smoke test","call_type":"outbound","locale":"zh-CN"}')
AGENT_ID=$(echo "$AGENT" | jqget "['data']['id']")
echo "agent_id: $AGENT_ID"

echo "== 4. put prompt + engines + bind a skill =="
curl -fsS -X PUT "${AUTH[@]}" "$BASE_URL/api/v1/agents/$AGENT_ID/prompt" \
  -H 'Content-Type: application/json' \
  -d '{"system_prompt":"你是一名电话销售助手。","opening_mode":"preset","opening_content":"您好，我是 AI 语音助手，打扰您一分钟可以吗？"}' >/dev/null
curl -fsS -X PUT "${AUTH[@]}" "$BASE_URL/api/v1/agents/$AGENT_ID/engines" \
  -H 'Content-Type: application/json' \
  -d '{"llm":{"model":"default","temperature":0.7}}' >/dev/null
curl -fsS -X POST "${AUTH[@]}" "$BASE_URL/api/v1/agents/$AGENT_ID/skills" \
  -H 'Content-Type: application/json' \
  -d '{"template_id":"max-duration-hangup"}'; echo

echo "== 5. publish (async) + poll status =="
curl -fsS -X POST "${AUTH[@]}" "$BASE_URL/api/v1/agents/$AGENT_ID/publish"; echo
for _ in $(seq 1 10); do
  ST=$(curl -fsS "${AUTH[@]}" "$BASE_URL/api/v1/agents/$AGENT_ID/publish-status")
  echo "$ST"
  [[ "$(echo "$ST" | jqget "['data']['publish_status']")" == "1" ]] && break
  sleep 1
done

echo "== 6. create task =="
TASK=$(curl -fsS -X POST "${AUTH[@]}" "$BASE_URL/api/v1/tasks" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"冒烟测试任务\",\"agent_id\":\"$AGENT_ID\",\"max_concurrency\":3,\"dial_interval_ms\":100}")
TASK_ID=$(echo "$TASK" | jqget "['data']['id']")
echo "task_id: $TASK_ID"

echo "== 7. add one number + batch add + CSV import =="
curl -fsS -X POST "${AUTH[@]}" "$BASE_URL/api/v1/tasks/$TASK_ID/numbers" \
  -H 'Content-Type: application/json' \
  -d '{"phone":"13811112222","name":"张三","company":"测试公司"}'; echo
curl -fsS -X POST "${AUTH[@]}" "$BASE_URL/api/v1/tasks/$TASK_ID/numbers/batch" \
  -H 'Content-Type: application/json' \
  -d '[{"phone":"13811113333","name":"李四"},{"phone":"13811114444","name":"王五"}]'; echo
printf 'phone,name,company\n13811115555,赵六,甲公司\n13811116666,钱七,乙公司\nbad-phone,无效,丙公司\n' > /tmp/smoke-numbers.csv
curl -fsS -X POST "${AUTH[@]}" "$BASE_URL/api/v1/tasks/$TASK_ID/numbers/import" \
  -F "file=@/tmp/smoke-numbers.csv"; echo

echo "== 8. start task, wait for dial worker =="
curl -fsS -X POST "${AUTH[@]}" "$BASE_URL/api/v1/tasks/$TASK_ID/start"; echo
sleep 5
curl -fsS "${AUTH[@]}" "$BASE_URL/api/v1/tasks/$TASK_ID/stat?type=over_all"; echo

echo "== 9. list records =="
RECORDS=$(curl -fsS "${AUTH[@]}" "$BASE_URL/api/v1/tasks/$TASK_ID/records?page=1&page_size=10")
echo "$RECORDS" | python3 -m json.tool | head -40
REC_ID=$(echo "$RECORDS" | jqget "['data']['items'][0]['id']")
echo "first record: $REC_ID (simulated=$(echo "$RECORDS" | jqget "['data']['items'][0]['simulated']"))"

echo "== 10. record detail with transcript =="
curl -fsS "${AUTH[@]}" "$BASE_URL/api/v1/records/$REC_ID" | python3 -m json.tool | head -60

echo "== 11. account data =="
curl -fsS "${AUTH[@]}" "$BASE_URL/api/v1/account/data?range=7d"; echo

echo
echo "SMOKE OK: login -> agent -> publish -> task -> numbers -> start -> records"
