#!/usr/bin/env bash
# 41.11 变慢排查的全部实测：在一台单机实例（172.31.0.20）上做。
# 前置：先跑 ./real-tests.sh up 起网络与实例。
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p raw
say() { printf '\n\033[1m### %s\033[0m\n' "$*"; }
rc() { docker exec cli41 redis-cli -h 172.31.0.20 -p 7000 "$@"; }
run() { docker run --rm --net cn41 -v "$PWD":/w -w /w alpine:3.20 "$@"; }

bigkey() {
  say "一条 O(N) 命令有多慢：10 万 field 的 hash"
  rc config set slowlog-log-slower-than 5000 >/dev/null
  run /w/bin/c411-slow -addr=172.31.0.20:7000 2>&1
  say "--bigkeys 扫出来的结果"
  rc --bigkeys 2>&1 | grep -E 'Biggest|Sampled|hashs' || true
}

intrinsic() {
  say "固有延迟基线：空闲"
  out=$(docker exec cli41 redis-cli -h 172.31.0.20 -p 7000 --intrinsic-latency 2 2>&1)
  echo "$out" | grep 'Max latency so far' | tail -1
  echo "$out" | tail -2
  say "固有延迟：把容器 CPU 限到 0.2 核（模拟 CPU 争用）"
  docker update --cpus=0.2 rslow >/dev/null
  out=$(docker exec cli41 redis-cli -h 172.31.0.20 -p 7000 --intrinsic-latency 2 2>&1)
  echo "$out" | grep 'Max latency so far' | tail -1
  echo "$out" | tail -2
  docker update --cpus=0 rslow >/dev/null
}

memory() {
  say "碎片：反复灌删大 hash 之后"
  rc info memory | tr -d '\r' | grep -E 'used_memory_human|used_memory_rss_human|mem_fragmentation_ratio|allocator_frag_ratio'
  say "碎片：刚起来的空实例（同样的比值高，但没有真碎片）"
  docker rm -f rfresh >/dev/null 2>&1 || true
  docker run -d --name rfresh --net cn41 --ip 172.31.0.21 redis:7.4-alpine \
    redis-server --port 7000 --save '' --appendonly no --dir /data >/dev/null
  sleep 1
  docker exec cli41 redis-cli -h 172.31.0.21 -p 7000 set a 1 >/dev/null
  docker exec cli41 redis-cli -h 172.31.0.21 -p 7000 info memory | tr -d '\r' |
    grep -E 'used_memory_human|used_memory_rss_human|mem_fragmentation_ratio|allocator_frag_ratio'
  say "fork：BGSAVE 之后"
  rc bgsave >/dev/null
  sleep 1
  rc info stats | tr -d '\r' | grep -E 'latest_fork_usec|rdb_last_bgsave_status'
}

aof() {
  say "AOF 三档对延迟分布的影响（同一台实例，4 并发 3 秒）"
  rc config set appendonly no >/dev/null
  run /w/bin/c411-probe -label="无 AOF"
  rc config set appendonly yes >/dev/null
  sleep 3
  rc config set appendfsync everysec >/dev/null
  run /w/bin/c411-probe -label="AOF everysec"
  rc config set appendfsync always >/dev/null
  run /w/bin/c411-probe -label="AOF always"
  rc config set appendfsync everysec >/dev/null
}

buffers() {
  say "输出缓冲默认值"
  rc config get client-output-buffer-limit | tr -d '\r'
  say "一个真实的 client list 行（压测期间）"
  docker exec cli41 redis-benchmark -h 172.31.0.20 -p 7000 -t set -n 200000 -c 20 -q >/dev/null 2>&1 &
  sleep 1
  rc client list | head -2
  wait
}

case "${1:-all}" in
  bigkey) bigkey ;;
  intrinsic) intrinsic ;;
  memory) memory ;;
  aof) aof ;;
  buffers) buffers ;;
  all) bigkey; intrinsic; memory; aof; buffers ;;
esac
