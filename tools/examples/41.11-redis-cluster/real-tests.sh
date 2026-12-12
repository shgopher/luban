#!/usr/bin/env bash
# 41.11 生产版全部实测：3 主 3 从集群 + 一台单机实例。
# 在 macOS + Docker Desktop 上跑，约 2 分钟。原始回显落在 raw/ 下。
set -euo pipefail
cd "$(dirname "$0")"

NET=cn41
IP10=172.31.0.10; IP11=172.31.0.11; IP12=172.31.0.12
IP13=172.31.0.13; IP14=172.31.0.14; IP15=172.31.0.15
SLOT=12182
mkdir -p raw

say() { printf '\n\033[1m### %s\033[0m\n' "$*"; }
rc() { docker exec cli41 redis-cli -h "$1" -p 7000 "${@:2}"; }

up() {
  say "起 6 个节点（3 主 3 从）+ 一台单机实例"
  docker network inspect $NET >/dev/null 2>&1 || docker network create --subnet 172.31.0.0/24 $NET
  docker rm -f cli41 rslow rc410 rc411 rc412 rc413 rc414 rc415 >/dev/null 2>&1 || true
  for i in 0 1 2 3 4 5; do
    ip=172.31.0.1$i
    docker run -d --name rc41$i --net $NET --ip $ip redis:7.4-alpine \
      redis-server --port 7000 --cluster-enabled yes --cluster-config-file nodes.conf \
      --cluster-node-timeout 5000 --cluster-announce-ip $ip --cluster-announce-port 7000 \
      --save '' --appendonly no --dir /data >/dev/null
  done
  docker run -d --name rslow --net $NET --ip 172.31.0.20 redis:7.4-alpine \
    redis-server --port 7000 --save '' --appendonly no --dir /data >/dev/null
  docker run -d --name cli41 --net $NET redis:7.4-alpine sleep 100000 >/dev/null
  sleep 2
  docker run --rm --net $NET redis:7.4-alpine redis-cli --cluster create \
    $IP10:7000 $IP11:7000 $IP12:7000 $IP13:7000 $IP14:7000 $IP15:7000 \
    --cluster-replicas 1 --cluster-yes >/dev/null
  for _ in $(seq 1 20); do
    [ "$(rc $IP10 cluster info | tr -d '\r' | awk -F: '/cluster_state/{print $2}')" = "ok" ] && break
    sleep 1
  done
  say "集群状态"
  rc $IP10 cluster info | tr -d '\r' | grep -E 'cluster_state|slots_assigned|known_nodes|cluster_size'
  rc $IP10 cluster nodes | awk '{print $2,$3,$9}' | sort
  # 慢日志阈值调到 5ms，方便把「一次 MIGRATE 卡多久」记下来
  for h in $IP10 $IP11 $IP12; do rc $h config set slowlog-log-slower-than 5000 >/dev/null; done
}

run_go() { docker run --rm --net $NET -v "$PWD":/w -w /w alpine:3.20 "$@"; }

facts() {
  say "槽号：CRC16 取余"
  for k in foo bar user:1 order:9 '{tag}a' '{tag}b' 'a{tag}' '{foo}load:1'; do
    printf '%-14s %s\n' "$k" "$(rc $IP12 cluster keyslot "$k")"
  done
  say "错节点写入 / 跨槽多 key / 属主与副本的 key 计数"
  docker exec cli41 redis-cli -h $IP12 -p 7000 set foo v1
  rc $IP10 set foo v2 || true
  rc $IP10 mget foo bar || true
  rc $IP10 cluster countkeysinslot $SLOT || true
  rc $IP12 cluster countkeysinslot $SLOT || true
}

client_demo() {
  say "实验①-a 裸客户端只碰到 MOVED：2 次请求"
  run_go /w/bin/c411-raw -key=foo 2>&1

  say "实验①-b 造出「槽迁移中」：先搬 key，槽归属还没改"
  SRCID=$(rc $IP12 cluster myid); TGTID=$(rc $IP10 cluster myid)
  rc $IP10 cluster setslot $SLOT importing $SRCID
  rc $IP12 cluster setslot $SLOT migrating $TGTID
  rc $IP12 migrate $IP10 7000 "" 0 5000 keys foo
  echo "源节点该槽 key 数: $(rc $IP12 cluster countkeysinslot $SLOT)  目标节点: $(rc $IP10 cluster countkeysinslot $SLOT)"

  say "实验①-c 四种客户端在 ASK 面前的表现"
  echo "--- A 长连接 + ASKING"
  run_go /w/bin/c411-raw -key=foo -max=8 2>&1
  echo "--- B 跟 ASK 但不发 ASKING"
  run_go /w/bin/c411-raw -key=foo -ask=false -max=8 2>&1
  echo "--- C 每条命令新建连接（ASKING 就这样丢了）"
  run_go /w/bin/c411-raw -key=foo -newconn -max=8 2>&1
  echo "--- D 完全不认重定向"
  run_go /w/bin/c411-raw -key=foo -follow=false 2>&1

  say "实验①-d 收尾：SETSLOT NODE，槽正式换主人"
  for h in $IP10 $IP11 $IP12; do rc $h cluster setslot $SLOT node $TGTID; done
  echo "旧属主读 foo → $(rc $IP12 get foo)"
  echo "新属主读 foo → $(rc $IP10 get foo)"
}

load_demo() {
  say "实验② 基线：go-redis 集群客户端 8 并发 5 秒（无迁移）"
  run_go /w/bin/c411-goredis -dur=5s -prefix='{foo}load:' 2>&1
}

migrate_demo() {
  say "实验③ 带着负载迁移一个槽：2000 个小 key + 1 个 20 万 field 的 hash"
  docker rm -f load41 >/dev/null 2>&1 || true
  docker run -d --name load41 --net $NET -v "$PWD":/w -w /w alpine:3.20 \
    /w/bin/c411-goredis -dur=45s -prefix='{foo}load:' >/dev/null
  sleep 2
  run_go /w/bin/c411-migrate -slot=$SLOT -tag=foo -keys=2000 -big=200000 2>&1
  sleep 1
  say "实验②-b 同一段负载，在迁移期间的统计（对比基线）"
  sleep 45
  docker logs load41 2>&1 || true
}

slowlog_demo() {
  say "实验④ 源节点慢日志里能查到这次 MIGRATE"
  rc $IP10 slowlog get 5 | tr -d '\r'
}

main() {
  case "${1:-all}" in
    up) up ;;
    facts) facts ;;
    client) client_demo ;;
    load) load_demo ;;
    migrate) migrate_demo ;;
    slowlog) slowlog_demo ;;
    all) up; facts; client_demo; load_demo; migrate_demo; slowlog_demo ;;
  esac
}
main "$@"
