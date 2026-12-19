#!/usr/bin/env bash
# 63.4 生产版远程实测：分阶段跑，每段把真实回显写进 /root/luban634/logs/
set -u
DIR=$(cd "$(dirname "$0")" && pwd)
LOGS=${LOGS:-$DIR/logs/remote}
REDIS_IMAGE=${REDIS_IMAGE:-redis:7-alpine}
LOADGEN=${LOADGEN:-$DIR/.build/loadgen}
RCLI="docker exec luban634-redis redis-cli"
mkdir -p "$LOGS"

wait_redis() {
  for _ in $(seq 1 150); do
    docker exec luban634-redis redis-cli ping 2>/dev/null | grep -q PONG && return 0
    sleep 0.2
  done
  echo "redis not ready"
  return 1
}

wait_app() {
  port=$1
  for _ in $(seq 1 150); do
    curl -s -m 1 "http://127.0.0.1:$port/healthz" 2>/dev/null | grep -q '"ok"' && return 0
    sleep 0.2
  done
  echo "app on $port not ready"
  return 1
}

start_apps() {
  docker rm -f luban634-app1 luban634-app2 >/dev/null 2>&1 || true
  docker run -d --name luban634-app1 --network luban634-net -p 127.0.0.1:18081:8080 \
    -e INSTANCE=app1 -e REDIS_ADDR=luban634-redis:6379 -e QUOTA_PER_MIN=10 -e EPSILON_PCT=10 "$@" luban634-app:1.0 >/dev/null
  docker run -d --name luban634-app2 --network luban634-net -p 127.0.0.1:18082:8080 \
    -e INSTANCE=app2 -e REDIS_ADDR=luban634-redis:6379 -e QUOTA_PER_MIN=10 -e EPSILON_PCT=10 "$@" luban634-app:1.0 >/dev/null
  wait_app 18081 && wait_app 18082
}

clear_quota() {
  keys=$($RCLI --scan --pattern 'rec:quota*' | tr '\n' ' ')
  [ -n "$keys" ] && $RCLI del $keys >/dev/null
}

align_minute() {
  s=$(date +%S); s=$((10#$s))
  [ "$s" -ge 35 ] && sleep $((62 - s))
  return 0
}

sleep_next_minute() {
  s=$(date +%S); s=$((10#$s))
  sleep $((61 - s))
}

seed_data() {
  docker run --rm --network luban634-net -e REDIS_ADDR=luban634-redis:6379 luban634-app:1.0 -seed >/dev/null
}

count_explore() { grep -c '"mode":"explore"' "$1"; }

run_200() {
  out=$1
  : > "$out"
  for i in $(seq 1 200); do
    if [ $((i % 2)) -eq 0 ]; then p=18082; else p=18081; fi
    curl -s "http://127.0.0.1:$p/recommend?user=u1&rid=r$i" >> "$out"
  done
  total=$(wc -l < "$out")
  ex=$(count_explore "$out" || true)
  echo "requests=$total explore=$ex exploit=$((total - ex)) explore_pct=$(awk -v e="$ex" -v t="$total" 'BEGIN{printf "%.1f", e*100/t}')%"
  echo "app1_explore=$(grep '"instance":"app1"' "$out" | grep -c '"mode":"explore"') app2_explore=$(grep '"instance":"app2"' "$out" | grep -c '"mode":"explore"')"
}

rec_until_exploit() {
  user=$1
  for k in $(seq 1 40); do
    out=$(curl -s "http://127.0.0.1:18081/recommend?user=$user&rid=rt-$user-$k")
    case "$out" in
      *'"mode":"exploit"'*) echo "$out"; return 0 ;;
    esac
  done
  echo "$out"
}

phase_quota() {
  seed_data
  {
    echo "=== 阶段 A：两个实例共享 Redis 7 配额（QUOTA_PER_MIN=10 EPSILON_PCT=10）==="
    echo "redis_version=$($RCLI info server | grep redis_version | tr -d '\r')"
    align_minute
    clear_quota
    run_200 /tmp/a.txt
    key=$($RCLI --scan --pattern 'rec:quota:*' | head -1)
    echo "quota_key=$key GET=$($RCLI get "$key") PTTL=$($RCLI pttl "$key")"
    echo "sample_explore=$(grep '"mode":"explore"' /tmp/a.txt | head -1)"
    echo "sample_exploit=$(grep '"mode":"exploit"' /tmp/a.txt | head -1)"
  } > "$LOGS/prod-quota.txt" 2>&1
  cat "$LOGS/prod-quota.txt"
}

phase_naive() {
  seed_data
  start_apps -e QUOTA_MODE=naive -e REDIS_TIMEOUT_MS=500
  {
    echo "=== 阶段 B（失败路径一）：GET 再 SET 非原子（QUOTA_MODE=naive，220 个探索候选并发，超时临时放宽到 500ms 防止 1 核机器误降级）==="
    align_minute
    clear_quota
    out=$($LOADGEN -c 60 -rounds 10)
    echo "naive: $out"
    key=$($RCLI --scan --pattern 'rec:quota:*' | head -1)
    echo "naive: quota_key=$key GET=$($RCLI get "$key")"
    echo "--- 修复后（默认 Lua 原子，同样 500ms 超时）：同一批 220 个候选并发 ---"
    start_apps -e REDIS_TIMEOUT_MS=500
    align_minute
    clear_quota
    out=$($LOADGEN -c 60 -rounds 10)
    echo "lua:   $out"
    key=$($RCLI --scan --pattern 'rec:quota:*' | head -1)
    echo "lua:   quota_key=$key GET=$($RCLI get "$key")"
  } > "$LOGS/prod-fail-naive.txt" 2>&1
  cat "$LOGS/prod-fail-naive.txt"
}

phase_fixedkey() {
  seed_data
  start_apps -e QUOTA_KEY_MODE=fixed
  $RCLI del rec:quota >/dev/null
  {
    echo "=== 阶段 C（失败路径二）：配额 key 写死成 rec:quota、不设过期 ==="
    echo "round1:"
    align_minute
    run_200 /tmp/c1.txt
    echo "  TTL rec:quota=$($RCLI ttl rec:quota) GET rec:quota=$($RCLI get rec:quota)"
    echo "round2（下一分钟，同一个 key 仍然写满）:"
    sleep_next_minute
    run_200 /tmp/c2.txt
    echo "  TTL rec:quota=$($RCLI ttl rec:quota) GET rec:quota=$($RCLI get rec:quota)"
    echo "sample_round2=$(head -1 /tmp/c2.txt)"
  } > "$LOGS/prod-fail-fixedkey.txt" 2>&1
  cat "$LOGS/prod-fail-fixedkey.txt"
}

phase_down() {
  seed_data
  start_apps
  $RCLI set rec:cfg:explore 1 >/dev/null
  $RCLI del rec:quota >/dev/null 2>&1 || true
  {
    echo "=== 阶段 D（失败路径三）：Redis 卡住（docker pause）→ 150ms 超时降级 ==="
    docker pause luban634-redis >/dev/null
    curl -s -m 3 -w '\nhttp_code=%{http_code} time_total=%{time_total}s\n' "http://127.0.0.1:18081/recommend?user=u1&rid=down1"
    curl -s -m 3 -w '\nhttp_code=%{http_code} time_total=%{time_total}s\n' "http://127.0.0.1:18082/recommend?user=u1&rid=down2"
    docker unpause luban634-redis >/dev/null
    sleep 0.5
    echo "恢复后: $(curl -s "http://127.0.0.1:18081/recommend?user=u1&rid=up1")"
    echo "app1 日志:"
    docker logs luban634-app1 2>&1 | grep WARN | tail -2
  } > "$LOGS/prod-fail-redisdown.txt" 2>&1
  cat "$LOGS/prod-fail-redisdown.txt"
}

phase_rollback() {
  seed_data
  start_apps
  {
    echo "=== 阶段 E（可退）：SET rec:cfg:explore 0 关探索，1 恢复 ==="
    align_minute
    clear_quota
    $RCLI set rec:cfg:explore 0 >/dev/null
    echo "explore=0 时:"
    run_200 /tmp/e1.txt
    echo "  sample=$(head -1 /tmp/e1.txt)"
    $RCLI set rec:cfg:explore 1 >/dev/null
    clear_quota
    echo "explore=1 且清空配额后:"
    run_200 /tmp/e2.txt
    echo "  sample=$(grep '"mode":"explore"' /tmp/e2.txt | head -1)"
  } > "$LOGS/prod-rollback.txt" 2>&1
  cat "$LOGS/prod-rollback.txt"
}

phase_realtime() {
  start_apps
  seed_data
  {
    echo "=== 阶段 F：实时 CTR 窗口与最近点击类目 ==="
    echo "--- u2 最近点击类目（近线行为特征） ---"
    echo "u2_before: $(rec_until_exploit u2)"
    echo "u2_click_item05: $(curl -s -X POST -d '{"user":"u2","item":"item-05","type":"click"}' http://127.0.0.1:18081/event)"
    min=$(( $(date +%s) / 60 ))
    echo "recent_key=rec:recent:u2:cat:$min"
    $RCLI hgetall "rec:recent:u2:cat:$min"
    echo "TTL rec:recent:u2:cat:$min=$($RCLI ttl "rec:recent:u2:cat:$min")"
    echo "u2_after: $(rec_until_exploit u2)"
    echo "--- u1 物品实时 CTR 窗口（20 曝光 15 点击 item-04） ---"
    for _ in $(seq 1 19); do curl -s -X POST -d '{"user":"u9","item":"item-04","type":"show"}' http://127.0.0.1:18081/event >/dev/null; done
    echo "show20: $(curl -s -X POST -d '{"user":"u9","item":"item-04","type":"show"}' http://127.0.0.1:18081/event)"
    for _ in $(seq 1 14); do curl -s -X POST -d '{"user":"u9","item":"item-04","type":"click"}' http://127.0.0.1:18081/event >/dev/null; done
    echo "click15: $(curl -s -X POST -d '{"user":"u9","item":"item-04","type":"click"}' http://127.0.0.1:18081/event)"
    echo "live_hash:"
    $RCLI hgetall rec:ctr:live:item-04
    echo "TTL rec:ctr:live:item-04=$($RCLI ttl rec:ctr:live:item-04)"
    echo "u1_after: $(rec_until_exploit u1)"
    echo "offline_snapshot（T+1 快照没变）:"
    $RCLI hmget rec:offline_ctr item-02 item-04 item-06
  } > "$LOGS/prod-realtime.txt" 2>&1
  cat "$LOGS/prod-realtime.txt"
}

case "${1:-all}" in
  setup)
    docker rm -f luban634-redis luban634-app1 luban634-app2 >/dev/null 2>&1 || true
    docker network rm luban634-net >/dev/null 2>&1 || true
    docker network create luban634-net >/dev/null
    docker run -d --name luban634-redis --network luban634-net --network-alias luban634-redis \
      -p 127.0.0.1:16379:6379 $REDIS_IMAGE redis-server --save "" --appendonly no >/dev/null
    wait_redis && echo "redis ready: $($RCLI info server | grep redis_version | tr -d '\r')"
    docker run --rm --network luban634-net -e REDIS_ADDR=luban634-redis:6379 luban634-app:1.0 -seed
    start_apps
    echo "apps ready"
    ;;
  a) phase_quota ;;
  b) phase_naive ;;
  c) phase_fixedkey ;;
  d) phase_down ;;
  e) phase_rollback ;;
  f) phase_realtime ;;
  all) phase_quota; phase_naive; phase_fixedkey; phase_down; phase_rollback; phase_realtime ;;
  *) echo "usage: $0 setup|a|b|c|d|e|f|all" ;;
esac