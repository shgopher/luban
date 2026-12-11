#!/usr/bin/env bash
# 45.3 搜索引擎架构的实验编排：起一个三节点的 Elasticsearch 8.15.3 集群，
# 再跑生产层的分片/副本/refresh 实验。
#
#   ./run.sh up        # 起 node-a(9231) + node-b(9232) + node-c(9233)，已运行则复用
#   ./run.sh demo      # 跑 es/main.go（生产层八步）
#   ./run.sh failover  # 停 node-c → 看分片/健康/查询/写入 → 重启 node-c → 等副本补回
#   ./run.sh quorum    # 停 node-b + node-c，只剩 1/3 票，看集群怎么回 503；再重启两者
#   ./run.sh down      # 停掉本脚本起的三个节点
#   ./run.sh all       # up + demo
#
# 为什么是三节点：ES 的 master 选举要多数派。两个 master 合格节点的集群，
# 挂掉任意一个就凑不出多数派（2 份投票要 2 票），整个集群回 503 master_not_discovered；
# 三个节点挂一个还剩 2/3，能选主、能继续读写。这个坑在正文「副本数与故障域」那节有实测。
#
# 环境变量：PORT_A(9231) PORT_B(9232) PORT_C(9233) ES_VERSION(8.15.3) CACHE(<仓库>/.cache/es453)
# 复用 45.2 已下载的 elasticsearch-8.15.3 解压目录（同一台机器上不用下两遍 430MB）。
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." && pwd)"
PORT_A="${PORT_A:-9231}"
PORT_B="${PORT_B:-9232}"
PORT_C="${PORT_C:-9233}"
ES_VERSION="${ES_VERSION:-8.15.3}"
CACHE="${CACHE:-$ROOT/.cache/es453}"
SHARED_HOME="$ROOT/.cache/es/elasticsearch-$ES_VERSION"
ES_HOME="${ES_HOME:-$SHARED_HOME}"
URL_A="http://127.0.0.1:$PORT_A"

log() { printf '\033[36m[45.3]\033[0m %s\n' "$*"; }

health() { curl -fsS --noproxy '*' -m 2 "$URL_A/_cluster/health?wait_for_status=$1&timeout=60s" >/dev/null 2>&1; }

wait_health() {
  for _ in $(seq 1 60); do
    if health "$1"; then return 0; fi
    sleep 2
  done
  log "集群没在 120 秒内到 $1，看日志：$CACHE/logs-a"
  return 1
}

start_node() { # $1=名字 $2=http 端口 $3=transport 端口 $4=数据目录后缀
  local name="$1" http="$2" transport="$3" d="$4"
  if curl -fsS --noproxy '*' -m 2 "http://127.0.0.1:${http}/" >/dev/null 2>&1; then
    log "复用 ${name}（127.0.0.1:${http}）"
    return 0
  fi
  log "启动 ${name}：http=${http} transport=${transport} heap=640m 数据=$CACHE/data-${d}"
  ES_JAVA_OPTS="-Xms640m -Xmx640m" "$ES_HOME/bin/elasticsearch" \
    -Ecluster.name=luban453 \
    -Enode.name="$name" \
    -Enode.roles='[master,data,ingest]' \
    -Ediscovery.seed_hosts='["127.0.0.1:9331","127.0.0.1:9332","127.0.0.1:9333"]' \
    -Ecluster.initial_master_nodes='["node-a","node-b","node-c"]' \
    -Expack.security.enabled=false \
    -Ehttp.port="$http" \
    -Etransport.port="$transport" \
    -Epath.data="$CACHE/data-${d}" \
    -Epath.logs="$CACHE/logs-${d}" \
    -Enetwork.host=127.0.0.1 \
    >"$CACHE/$name.out" 2>&1 &
  echo $! >"$CACHE/$name.pid"
}

up() {
  if [ ! -x "$ES_HOME/bin/elasticsearch" ]; then
    log "下载 elasticsearch-$ES_VERSION（约 430MB，只需一次）并解压到 $ROOT/.cache/es"
    mkdir -p "$(dirname "$SHARED_HOME")" "$CACHE"
    curl -fL --noproxy '*' --progress-bar -o "$CACHE/es.tar.gz" \
      "https://artifacts.elastic.co/downloads/elasticsearch/elasticsearch-$ES_VERSION-darwin-aarch64.tar.gz"
    tar -xzf "$CACHE/es.tar.gz" -C "$(dirname "$SHARED_HOME")"
    rm -f "$CACHE/es.tar.gz"
  fi
  mkdir -p "$CACHE"
  start_node node-a "$PORT_A" 9331 a
  start_node node-b "$PORT_B" 9332 b
  start_node node-c "$PORT_C" 9333 c
  wait_health green || true
  # 本机磁盘常年高水位，不关掉 ES 会拒绝分配分片（索引一直 red），实验环境直接关
  curl -fsS --noproxy '*' -XPUT "$URL_A/_cluster/settings" -H 'Content-Type: application/json' \
    -d '{"persistent":{"cluster.routing.allocation.disk.threshold_enabled":false}}' >/dev/null
  curl -fsS --noproxy '*' "$URL_A/_cat/nodes?v&h=name,http_address,node.role,heap.max,disk.avail" || true
}

run_es() { # 统一入口：GOCACHE 不可写时退到仓库内缓存
  if ! mkdir -p "$(go env GOCACHE)" 2>/dev/null || [ ! -w "$(go env GOCACHE)" ]; then
    export GOCACHE="$ROOT/.cache/gocache"
  fi
  (cd "$HERE/es" && ES_URL="$URL_A" CACHE="$CACHE" go run . -mode="$1")
}

demo() { run_es demo; }

failover() {
  log "停 node-c（模拟一台机器挂掉；三节点还剩 2/3，能选出 master）"
  run_es kill
  if [ -f "$CACHE/node-c.pid" ]; then
    kill "$(cat "$CACHE/node-c.pid")" 2>/dev/null || true
    rm -f "$CACHE/node-c.pid"
  fi
  run_es down
  log "重启 node-c，等副本自动补回"
  start_node node-c "$PORT_C" 9333 c
  run_es recover
}

quorum() {
  log "停 node-b 与 node-c：3 个 master 合格节点只剩 1 个，凑不出多数派"
  for n in node-b node-c; do
    if [ -f "$CACHE/$n.pid" ]; then
      kill "$(cat "$CACHE/$n.pid")" 2>/dev/null || true
      rm -f "$CACHE/$n.pid"
    fi
  done
  run_es quorum
  log "重启 node-b 与 node-c"
  start_node node-b "$PORT_B" 9332 b
  start_node node-c "$PORT_C" 9333 c
  run_es recover
}

down() {
  for n in node-a node-b node-c; do
    if [ -f "$CACHE/$n.pid" ]; then
      kill "$(cat "$CACHE/$n.pid")" 2>/dev/null || true
      rm -f "$CACHE/$n.pid"
      log "已停止 $n"
    fi
  done
}

case "${1:-all}" in
  up) up ;;
  demo) demo ;;
  failover) failover ;;
  quorum) quorum ;;
  down) down ;;
  all) up; demo ;;
  *) echo "用法：$0 {up|demo|failover|quorum|down|all}"; exit 2 ;;
esac
