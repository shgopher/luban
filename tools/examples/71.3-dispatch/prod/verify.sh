#!/usr/bin/env bash
# 71.3 增补生产版：Redis 8.10.2 + Lua 原子派单 / 超时重派 / 骑手离线 / 暂停开关 / 回滚 / 并发抢单
set -euo pipefail
cd "$(dirname "$0")"
C=luban713-dispatch
PORT=16394
docker rm -f "$C" >/dev/null 2>&1 || true
docker run -d --name "$C" -p 127.0.0.1:$PORT:6379 \
  -v "$PWD/lua":/lua:ro redis:8.10.2 \
  redis-server --port 6379 --save '' --appendonly no >/dev/null
for i in $(seq 1 40); do
  if docker exec "$C" redis-cli ping 2>/dev/null | grep -q PONG; then break; fi
  sleep 0.25
done
R() { docker exec "$C" redis-cli "$@"; }
LUA() { local f=$1; shift; docker exec "$C" redis-cli --eval "/lua/$f" "$@"; }
claim() { # order rider ttlMs
  LUA claim.lua dispatch:paused "dispatch:order:$1:lock" "dispatch:order:$1:owner" \
    "dispatch:rider:$2:busy" "dispatch:rider:$2:online" dispatch:pending , "$1" "$2" "$3"
}
accept() { LUA accept.lua "dispatch:order:$1:owner" "dispatch:order:$1:lock" "dispatch:rider:$2:busy" , "$2"; }

echo "=== 0) 版本与初始状态 ==="
R INFO server | grep -E "^redis_version"
for r in r1 r2 r3 r4 r5 r6 r7 c1 c2 c3 c4 c5 c6 c7 c8 c9 c10; do R SET "dispatch:rider:$r:online" 1 >/dev/null; done
echo "online riders: $(R KEYS 'dispatch:rider:*:online' | wc -l | tr -d ' ')"

echo "=== 1) 原子占位：同一订单重复派单被拦、忙碌骑手被拦、离线骑手被拦 ==="
echo -n "o1 派给 r1（ttl 30s）→ "; claim o1 r1 30000
echo -n "o1 再派给 r2 → "; claim o1 r2 30000
echo -n "o2 派给 r2 → "; claim o2 r2 30000
echo -n "r1（已忙于 o1）再领 o3 → "; claim o3 r1 30000
echo -n "o4 派给离线的 r5? （先下线 r5）→ "; R DEL dispatch:rider:r5:online >/dev/null; claim o4 r5 30000
echo "o1 owner=$(R GET dispatch:order:o1:owner)  lock_ttl=$(R PTTL dispatch:order:o1:lock)ms"
echo -n "o1 由 r1 接单 → "; accept o1 r1
echo -n "o1 重复接单 → "; accept o1 r1
echo "o1 owner=$(R GET dispatch:order:o1:owner) lock_exists=$(R EXISTS dispatch:order:o1:lock)"
echo -n "o2 由 r2 接单 → "; accept o2 r2

echo "=== 2) 接单超时回收：r3 未接单 → 释放回池 → 改派 r4 ==="
echo -n "o3 派给 r3（生产 ttl=30s，这里用 1500ms 便于演示）→ "; claim o3 r3 1500
echo -n "立即扫描超时（锁还在，未超时）→ "; LUA timeout.lua dispatch:order:o3:owner dispatch:order:o3:lock dispatch:rider:r3:busy dispatch:pending , r3 o3
sleep 1.7
echo "r3_busy_exists=$(R EXISTS dispatch:rider:r3:busy) o3_lock_exists=$(R EXISTS dispatch:order:o3:lock)"
echo -n "锁定过期后再扫描超时 → "; LUA timeout.lua dispatch:order:o3:owner dispatch:order:o3:lock dispatch:rider:r3:busy dispatch:pending , r3 o3
echo "pending=$(R LRANGE dispatch:pending 0 -1 | tr '\n' ' ')"
echo -n "o3 改派 r4 → "; claim o3 r4 30000
echo -n "o3 由 r4 接单 → "; accept o3 r4

echo "=== 3) 骑手离线：已接单的 r5 中途下线 → 订单回池 → 改派 r6 ==="
R SET dispatch:rider:r5:online 1 >/dev/null
echo -n "o4 派给 r5 → "; claim o4 r5 30000
echo -n "o4 由 r5 接单 → "; accept o4 r5
echo "o4 owner=$(R GET dispatch:order:o4:owner)"
echo -n "r5 离线（带单）→ "; LUA offline.lua dispatch:rider:r5:online dispatch:rider:r5:busy dispatch:order:o4:owner dispatch:order:o4:lock dispatch:pending , r5 o4
echo "r5_online_exists=$(R EXISTS dispatch:rider:r5:online) r5_busy_exists=$(R EXISTS dispatch:rider:r5:busy) pending=$(R LRANGE dispatch:pending 0 -1 | tr '\n' ' ')"
echo -n "o4 改派 r6 → "; claim o4 r6 30000
echo -n "o4 由 r6 接单 → "; accept o4 r6

echo "=== 4) 暂停开关：dispatch:paused 存在时新单全部拦下，移除后恢复 ==="
R RPUSH dispatch:pending o5 >/dev/null
R SET dispatch:paused 1 >/dev/null
echo -n "暂停中 o5 派给 r7 → "; claim o5 r7 30000
echo "o5 owner_exists=$(R EXISTS dispatch:order:o5:owner) pending=$(R LRANGE dispatch:pending 0 -1 | tr '\n' ' ')"
R DEL dispatch:paused >/dev/null
echo "已移除 dispatch:paused"
echo -n "恢复后 o5 派给 r7 → "; claim o5 r7 30000
echo -n "o5 由 r7 接单 → "; accept o5 r7
echo "pending_len=$(R LLEN dispatch:pending)"

echo "=== 5) 回滚/人工改派：撤销 r6 已接的 o4 → 改派 r3 ==="
echo -n "release o4 from r6 → "; LUA release.lua dispatch:order:o4:owner dispatch:order:o4:lock dispatch:rider:r6:busy , r6
echo "o4 owner_exists=$(R EXISTS dispatch:order:o4:owner) r6_busy_exists=$(R EXISTS dispatch:rider:r6:busy)"
echo -n "o4 改派 r3 → "; claim o4 r3 30000
echo -n "o4 由 r3 接单 → "; accept o4 r3

echo "=== 6) 并发抢单：10 个空闲骑手同时抢 o6，只有 1 个成功 ==="
rm -f /tmp/c73.*
for i in $(seq 1 10); do
  ( claim o6 "c$i" 30000 > /tmp/c73.$i ) &
done
wait
echo -n "各骑手返回码："; cat /tmp/c73.* | tr '\n' ' '; echo
echo -n "统计（返回码 次数）："; sort /tmp/c73.* | uniq -c | tr '\n' ';'; echo
echo "o6 owner=$(R GET dispatch:order:o6:owner) lock_exists=$(R EXISTS dispatch:order:o6:lock)"
rm -f /tmp/c73.*

echo "=== 7) 履约闭环指标 ==="
R HGETALL dispatch:metrics | paste - - | sort
echo "各订单状态："
for o in o1 o2 o3 o4 o5 o6; do echo "  $o owner=$(R GET dispatch:order:$o:owner)"; done

docker rm -f "$C" >/dev/null
