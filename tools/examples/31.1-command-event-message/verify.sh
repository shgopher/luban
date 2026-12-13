#!/usr/bin/env bash
# 31.1 生产版：Redis Streams 上验证「命令点对点、事件广播、信封字段、失败与回放」。
# 在远程 Ubuntu 24.04 / Docker 29.10.2 / redis:7.4.1-alpine 上实跑。
set -euo pipefail

C="luban31-redis"
if ! docker ps -a --format '{{.Names}}' | grep -qx "${C}"; then
  docker run -d --name "${C}" -p 6379:6379 redis:7.4.1-alpine >/dev/null
fi
for i in 1 2 3 4 5 6 7 8 9 10; do
  if docker exec "${C}" redis-cli ping 2>/dev/null | grep -q PONG; then break; fi
  sleep 0.3
done

r() { docker exec "${C}" redis-cli "$@"; }
P="demo$(date +%s)"

echo "### 环境"
echo "redis_version=$(r INFO server | tr -d '\r' | grep '^redis_version:' | cut -d: -f2)"
echo "prefix=${P}"

echo "### 1 命令：单消费者组，点对点"
r XGROUP CREATE "${P}:commands" order-svc 0 MKSTREAM
cid=$(r XADD "${P}:commands" '*' id c-1 type PlaceOrder trace_id t-1 schema_version 1 idempotency_key req-42 payload '{"order_id":"o-1","amount":99}')
echo "XADD command id=${cid}"
r XREADGROUP GROUP order-svc worker-1 COUNT 10 STREAMS "${P}:commands" '>'
r XACK "${P}:commands" order-svc "${cid}"
r XADD "${P}:replies" '*' command_id c-1 status accepted receipt pay-c-1
echo "--- 发起方读结果 ---"
r XREAD COUNT 10 STREAMS "${P}:replies" 0-0

echo "### 2 幂等：同一个键重复提交"
echo "SETNX first=$(r SETNX "${P}:idem:req-42" 1)"
echo "SETNX retry=$(r SETNX "${P}:idem:req-42" 1)"

echo "### 3 事件：两个消费者组，各自收到同一条"
r XGROUP CREATE "${P}:events" inventory-svc 0 MKSTREAM
r XGROUP CREATE "${P}:events" points-svc 0 MKSTREAM
eid=$(r XADD "${P}:events" '*' id e-1 type OrderPlaced trace_id t-1 causation_id "${cid}" schema_version 1 payload '{"order_id":"o-1","amount":99}')
echo "XADD event id=${eid}"
echo "--- inventory-svc ---"
r XREADGROUP GROUP inventory-svc worker-1 COUNT 10 STREAMS "${P}:events" '>'
echo "--- points-svc ---"
r XREADGROUP GROUP points-svc worker-1 COUNT 10 STREAMS "${P}:events" '>'

echo "### 4 失败路径：坏事件留在 pending，再进死信"
badid=$(r XADD "${P}:events" '*' id e-2 type BadPayload trace_id t-2 causation_id "${cid}" schema_version 1 payload 'not-json')
echo "XADD bad event id=${badid}"
r XREADGROUP GROUP points-svc worker-1 COUNT 10 STREAMS "${P}:events" '>'
echo "--- XPENDING before ---"
r XPENDING "${P}:events" points-svc
r XADD "${P}:dlq" '*' event_id "${badid}" reason bad-json
r XACK "${P}:events" points-svc "${badid}"
echo "--- XPENDING after ---"
r XPENDING "${P}:events" points-svc

echo "### 5 可退：新建回放组从 0-0 重读，不动原组"
r XGROUP CREATE "${P}:events" replay-20261213 0 MKSTREAM
r XREADGROUP GROUP replay-20261213 auditor COUNT 10 STREAMS "${P}:events" '>'
