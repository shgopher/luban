#!/usr/bin/env bash
# 用法：PORT=18061 OUT=../raw/local.txt bash run-demo.sh
# 只启动本脚本自己 build 的 server，并只 kill 自己记录的 PID。
set -u

port="${PORT:-18061}"
out="${OUT:-../raw/local.txt}"
log="${out%.txt}.server.log"
bin="./server"

go build -o "$bin" . || exit 1
: > "$out"
: > "$log"

start_server() {
  chain="$1"
  limit="$2"
  p="$3"
  CHAIN="$chain" RATE_LIMIT="$limit" "$bin" -addr ":$p" >>"$log" 2>&1 &
  pid=$!
  curl -sS --noproxy '*' --retry 15 --retry-connrefused --retry-delay 1 \
    "http://127.0.0.1:$p/debug/counters" >/dev/null 2>&1 || return 1
}

stop_server() {
  kill "$pid" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
}

req() {
  label="$1"; shift
  printf '\n=== %s ===\n' "$label" >> "$out"
  curl -sS --noproxy '*' -i "$@" >> "$out"
  printf '\n' >> "$out"
}

printf '## 正确顺序 CHAIN=good，RATE_LIMIT=5，端口 %s\n' "$port" >> "$out"
start_server good 5 "$port" || exit 1
req '1 成功：等级 3，10000 分打 85 折' -X POST "http://127.0.0.1:$port/orders" \
  -H 'Authorization: Bearer good-token' -H 'Idempotency-Key: k1' \
  -H 'Content-Type: application/json' -d '{"user_id":"U1","amount":10000,"level":3}'
req '2 同幂等键重放：业务前拦住' -X POST "http://127.0.0.1:$port/orders" \
  -H 'Authorization: Bearer good-token' -H 'Idempotency-Key: k1' \
  -H 'Content-Type: application/json' -d '{"user_id":"U1","amount":10000,"level":3}'
req '3 未认证 + 坏参数：应在 validate 之前被 401 拦住' -X POST "http://127.0.0.1:$port/orders" \
  -H 'Idempotency-Key: k2' -H 'Content-Type: application/json' -d '{"user_id":"","amount":-1,"level":9}'
req '4 已认证但参数错：400' -X POST "http://127.0.0.1:$port/orders" \
  -H 'Authorization: Bearer good-token' -H 'Idempotency-Key: k3' \
  -H 'Content-Type: application/json' -d '{"user_id":"U1","amount":-1,"level":3}'
req '5 处理器 panic：最外层 recovery 兜住' -X POST "http://127.0.0.1:$port/orders?panic=1" \
  -H 'Authorization: Bearer good-token' -H 'Idempotency-Key: k4' \
  -H 'Content-Type: application/json' -d '{"user_id":"U1","amount":500,"level":1}'
req '6 成功：等级 2，19900 分打 92 折' -X POST "http://127.0.0.1:$port/orders" \
  -H 'Authorization: Bearer good-token' -H 'Idempotency-Key: k5' \
  -H 'Content-Type: application/json' -d '{"user_id":"U1","amount":19900,"level":2}'
req '7 令牌耗尽：第 6 个 /orders 请求被 429 拦住' -X POST "http://127.0.0.1:$port/orders" \
  -H 'Authorization: Bearer good-token' -H 'Idempotency-Key: k6' \
  -H 'Content-Type: application/json' -d '{"user_id":"U2","amount":500,"level":1}'
req '8 计数器：validate_calls 只数真正走到校验的请求' "http://127.0.0.1:$port/debug/counters"
stop_server

legacy_port=$((port + 1))
printf '\n## 错序 CHAIN=legacy，端口 %s\n' "$legacy_port" >> "$out"
start_server legacy 20 "$legacy_port" || exit 1
req '9 未认证 + 坏参数：validate 排在 authz 前，先做校验' -X POST "http://127.0.0.1:$legacy_port/orders" \
  -H 'Idempotency-Key: k7' -H 'Content-Type: application/json' -d '{"user_id":"","amount":-1,"level":9}'
req '10 计数器：validate_calls=1 而 authz_denied=0' "http://127.0.0.1:$legacy_port/debug/counters"
stop_server

rollback_port=$((port + 2))
printf '\n## 可退：切回 CHAIN=good，端口 %s\n' "$rollback_port" >> "$out"
start_server good 20 "$rollback_port" || exit 1
req '11 回滚后再发一次正常请求' -X POST "http://127.0.0.1:$rollback_port/orders" \
  -H 'Authorization: Bearer good-token' -H 'Idempotency-Key: k9' \
  -H 'Content-Type: application/json' -d '{"user_id":"U2","amount":500,"level":1}'
stop_server

printf '\n=== server log（按顺序拼接，含两种链）===\n' >> "$out"
cat "$log" >> "$out"
printf '\n✓ raw: %s\n' "$out"
