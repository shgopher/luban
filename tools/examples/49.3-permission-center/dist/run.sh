#!/usr/bin/env bash
# 49.3 分布式缓存一致性：一键从零跑完四个场景。
# 幂等：先清端口、清 Redis key、重起 Redis；结束时杀掉本脚本起的 redis 与 PDP。
set -uo pipefail
cd "$(dirname "$0")"

ROOT=$(cd ../../../.. && pwd)
export GOFLAGS=-mod=mod
export GOMODCACHE="$ROOT/.cache/gomod"
export GOCACHE="$ROOT/.cache/gocache"
REDIS_PORT=6390
REDIS_DIR="$ROOT/.cache/redis-49-3"
OUT="$PWD/out"
BIN="$PWD/permctl"

NODE_PIDS=()
CURRENT_SCENARIO=""

say() { printf '\n=== %s ===\n' "$*"; }
note() { printf '%s\n' "$*"; }

kill_port() {
  local port=$1 pids
  pids=$(lsof -tiTCP:"$port" -sTCP:LISTEN 2>/dev/null || true)
  if [ -n "$pids" ]; then
    # shellcheck disable=SC2086
    kill -9 $pids 2>/dev/null || true
    sleep 0.1
  fi
}

stop_nodes() {
  local pid
  for pid in "${NODE_PIDS[@]:-}"; do
    [ -n "$pid" ] && kill "$pid" 2>/dev/null || true
  done
  for pid in "${NODE_PIDS[@]:-}"; do
    [ -n "$pid" ] && wait "$pid" 2>/dev/null || true
  done
  NODE_PIDS=()
  kill_port 18091
  kill_port 18092
}

cleanup() {
  stop_nodes
  redis-cli -p "$REDIS_PORT" shutdown nosave >/dev/null 2>&1 || true
  kill_port "$REDIS_PORT"
  if [ -n "$CURRENT_SCENARIO" ]; then
    note "[cleanup] 已停止 redis:$REDIS_PORT 与 PDP 节点（场景 $CURRENT_SCENARIO）"
  fi
}
trap cleanup EXIT INT TERM

start_redis() {
  kill_port "$REDIS_PORT"
  if redis-cli -p "$REDIS_PORT" ping >/dev/null 2>&1; then
    redis-cli -p "$REDIS_PORT" shutdown nosave >/dev/null 2>&1 || true
    sleep 0.2
  fi
  rm -rf "$REDIS_DIR"
  mkdir -p "$REDIS_DIR"
  redis-server --port "$REDIS_PORT" --bind 127.0.0.1 \
    --dir "$REDIS_DIR" --save '' --appendonly no --daemonize yes \
    --pidfile "$REDIS_DIR/redis.pid" --logfile "$REDIS_DIR/redis.log"
  local i
  for i in $(seq 1 50); do
    redis-cli -p "$REDIS_PORT" ping >/dev/null 2>&1 && return 0
    sleep 0.1
  done
  echo "redis-server 未在 :$REDIS_PORT 就绪" >&2
  return 1
}

wait_http() {
  local port=$1 i
  for i in $(seq 1 100); do
    if curl -fsS "http://127.0.0.1:$port/healthz" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.05
  done
  echo "PDP :$port 未就绪" >&2
  return 1
}

start_node() {
  local port=$1 poll=$2 reconcile=$3 log=$4
  "$BIN" pdp -addr ":$port" -redis "127.0.0.1:$REDIS_PORT" \
    -poll "$poll" -reconcile "$reconcile" >"$OUT/$log" 2>&1 &
  NODE_PIDS+=("$!")
  wait_http "$port"
  wait_log "$OUT/$log" 'event=subscription_ready' || true
  sleep 0.05
}

authz() {
  local port=$1 sub=$2 obj=$3 act=$4
  curl -sS "http://127.0.0.1:$port/authz?sub=$sub&obj=$obj&act=$act"
}

status() {
  local port=$1
  curl -sS "http://127.0.0.1:$port/status"
}

wait_log() {
  local file=$1 pattern=$2 i
  for i in $(seq 1 100); do
    grep -q "$pattern" "$file" 2>/dev/null && return 0
    sleep 0.05
  done
  return 1
}

# ------------------------------------------------------------------ setup
rm -rf "$OUT"
mkdir -p "$OUT"
mkdir -p "$GOMODCACHE" "$GOCACHE"

say "0. 构建与环境"
go version | tee "$OUT/00-env.txt"
redis-server --version | tee -a "$OUT/00-env.txt"
uname -m | tee -a "$OUT/00-env.txt"
go build -o "$BIN" . || { echo "go build 失败"; exit 1; }
start_redis
redis-cli -p "$REDIS_PORT" FLUSHALL >/dev/null
redis-cli -p "$REDIS_PORT" INFO server | grep -E 'redis_version|os:|arch_bits' | tee -a "$OUT/00-env.txt"
note "redis pid=$(cat "$REDIS_DIR/redis.pid" 2>/dev/null) dir=$REDIS_DIR（--save '' 关闭落盘）"

# ------------------------------------------------------------------ A
CURRENT_SCENARIO=A
say "A. 正常发布：两个节点都收敛（3 轮）"
"$BIN" seed >"$OUT/A-seed.txt"
cat "$OUT/A-seed.txt"
start_node 18091 200ms 3s A-node-18091.log
start_node 18092 200ms 3s A-node-18092.log
{
  echo '$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18091 u-alice invoice read
  echo
  echo '$ curl -s "http://127.0.0.1:18092/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18092 u-alice invoice read
  echo
} | tee "$OUT/A-baseline.txt"
"$BIN" measure -nodes 18091,18092 -rounds 3 -timeout 5s 2>&1 | tee "$OUT/A-measure.txt"
{
  echo '$ curl -s "http://127.0.0.1:18091/status"'
  status 18091; echo
  echo '$ curl -s "http://127.0.0.1:18092/status"'
  status 18092; echo
  echo '$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18091 u-alice invoice read; echo
} | tee "$OUT/A-final.txt"
stop_nodes

# ------------------------------------------------------------------ B
CURRENT_SCENARIO=B
say "B. 通知丢失：真实 CLIENT KILL 掉订阅，版本轮询兜底"
"$BIN" seed >/dev/null
start_node 18091 200ms 3s B-node-18091.log
start_node 18092 200ms 3s B-node-18092.log
{
  echo '$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18091 u-alice invoice read; echo
  echo '$ curl -s "http://127.0.0.1:18092/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18092 u-alice invoice read; echo
} | tee "$OUT/B-before.txt"
{
  echo '$ redis-cli -p 6390 CLIENT KILL TYPE pubsub'
  redis-cli -p "$REDIS_PORT" CLIENT KILL TYPE pubsub
  echo '$ redis-cli -p 6390 PUBSUB CHANNELS'
  redis-cli -p "$REDIS_PORT" PUBSUB CHANNELS
} | tee "$OUT/B-kill.txt"
wait_log "$OUT/B-node-18091.log" 'event=subscription_lost' || true
wait_log "$OUT/B-node-18092.log" 'event=subscription_lost' || true
{
  echo '--- node logs after CLIENT KILL ---'
  grep -h 'event=subscription_lost' "$OUT"/B-node-*.log
} | tee "$OUT/B-lost-log.txt"
"$BIN" stale -nodes 18091,18092 -grant manager:invoice:read \
  -sub u-alice -obj invoice -act read -expect true \
  -duration 6s -interval 5ms 2>&1 | tee "$OUT/B-stale.txt"
{
  echo '$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18091 u-alice invoice read; echo
  echo '$ curl -s "http://127.0.0.1:18092/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18092 u-alice invoice read; echo
  echo '$ curl -s "http://127.0.0.1:18091/status"'
  status 18091; echo
} | tee "$OUT/B-after.txt"
stop_nodes

# ------------------------------------------------------------------ C
CURRENT_SCENARIO=C
say "C. 版本轮询关闭 + 订阅丢失：只等 3s 全量对账"
"$BIN" seed >/dev/null
start_node 18092 0 3s C-node-18092.log
# 对齐到一次已经发生的对账，这样下一轮对账大约在 3s 后，能测到完整窗口
wait_log "$OUT/C-node-18092.log" 'event=reconcile_ok' || true
{
  echo '$ redis-cli -p 6390 CLIENT KILL TYPE pubsub'
  redis-cli -p "$REDIS_PORT" CLIENT KILL TYPE pubsub
  echo '$ redis-cli -p 6390 PUBSUB CHANNELS'
  redis-cli -p "$REDIS_PORT" PUBSUB CHANNELS
} | tee "$OUT/C-kill.txt"
wait_log "$OUT/C-node-18092.log" 'event=subscription_lost' || true
grep -h 'event=poll_disabled\|event=subscription_lost' "$OUT/C-node-18092.log" | tee "$OUT/C-lost-log.txt"
"$BIN" stale -nodes 18092 -grant employee:order:refund \
  -sub u-bob -obj order -act refund -expect true \
  -duration 6s -interval 5ms 2>&1 | tee "$OUT/C-stale.txt"
{
  echo '$ curl -s "http://127.0.0.1:18092/authz?sub=u-bob&obj=order&act=refund"'
  authz 18092 u-bob order refund; echo
  echo '$ curl -s "http://127.0.0.1:18092/status"'
  status 18092; echo
} | tee "$OUT/C-after.txt"
grep -h 'event=reconcile_ok\|event=snapshot_applied' "$OUT/C-node-18092.log" | tail -5 | tee "$OUT/C-reconcile-log.txt"
stop_nodes

# ------------------------------------------------------------------ D
CURRENT_SCENARIO=D
say "D. 坏快照：加载失败保留旧快照 + 告警，修复后恢复"
"$BIN" seed >/dev/null
start_node 18091 200ms 3s D-node-18091.log
start_node 18092 200ms 3s D-node-18092.log
{
  echo '$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18091 u-alice invoice read; echo
  echo '$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=order&act=read"'
  authz 18091 u-alice order read; echo
  echo '$ curl -s "http://127.0.0.1:18092/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18092 u-alice invoice read; echo
} | tee "$OUT/D-before.txt"
"$BIN" update -bad-json 2>&1 | tee "$OUT/D-bad-update.txt"
sleep 0.6
{
  echo '$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18091 u-alice invoice read; echo
  echo '$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=order&act=read"'
  authz 18091 u-alice order read; echo
  echo '$ curl -s "http://127.0.0.1:18092/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18092 u-alice invoice read; echo
  echo '$ curl -s "http://127.0.0.1:18091/status"'
  status 18091; echo
} | tee "$OUT/D-after-bad.txt"
grep -h 'snapshot_load_failed' "$OUT"/D-node-*.log | tee "$OUT/D-warn-log.txt"
"$BIN" update -rebuild -grant manager:invoice:read 2>&1 | tee "$OUT/D-fix-update.txt"
sleep 0.5
{
  echo '$ curl -s "http://127.0.0.1:18091/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18091 u-alice invoice read; echo
  echo '$ curl -s "http://127.0.0.1:18092/authz?sub=u-alice&obj=invoice&act=read"'
  authz 18092 u-alice invoice read; echo
} | tee "$OUT/D-after-fix.txt"
grep -h 'event=snapshot_applied' "$OUT"/D-node-*.log | tail -4 | tee "$OUT/D-fix-log.txt"
stop_nodes

# ------------------------------------------------------------------ summary
CURRENT_SCENARIO=""
say "汇总"
{
  echo "环境：$(go version) | $(redis-server --version) | $(uname -m) $(sw_vers -productVersion 2>/dev/null || true)"
  echo
  echo "-- A 正常发布（publish -> 两节点生效 ms）"
  grep -E '^(round|[0-9]+ )' "$OUT/A-measure.txt" || true
  echo
  echo "-- B 通知丢失（陈旧窗口 ms / 期间错误判定数）"
  grep '^node=' "$OUT/B-stale.txt" || true
  echo
  echo "-- C poll=0 + 订阅丢失（对账兜底）"
  grep '^node=' "$OUT/C-stale.txt" || true
  echo
  echo "-- D 坏快照"
  grep 'snapshot_load_failed' "$OUT/D-warn-log.txt" | head -2 || true
  echo "坏快照期间 u-alice invoice:read / order:read：$(grep -o '"allowed":[a-z]*' "$OUT/D-after-bad.txt" | head -2 | tr '\n' ' ')"
  echo "修复后 u-alice invoice:read：$(grep -o '"allowed":[a-z]*' "$OUT/D-after-fix.txt" | head -1)"
} | tee "$OUT/summary.txt"
note "全部输出在 $OUT/"
