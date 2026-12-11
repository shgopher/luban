#!/usr/bin/env bash
# 45.2 相关性排序实验的编排脚本：起 ES（带 analysis-smartcn）→ 跑两层演示。
#
#   ./run.sh up      # 下载并启动 ES 8.15.3 + smartcn（已在本机运行则直接复用）
#   ./run.sh demo    # 跑 es/main.go（生产层）+ code/main.go（原理层）
#   ./run.sh down    # 停掉本脚本起的 ES
#   ./run.sh all     # up + demo，结束不停 ES
#
# 环境变量：PORT（默认 9220）、ES_VERSION（默认 8.15.3）、CACHE（默认仓库 .cache/es）
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." && pwd)"
PORT="${PORT:-9220}"
ES_VERSION="${ES_VERSION:-8.15.3}"
CACHE="${CACHE:-$ROOT/.cache/es}"
ES_HOME="$CACHE/elasticsearch-$ES_VERSION"
ES_URL="http://127.0.0.1:$PORT"
PID_FILE="$CACHE/es.pid"

log() { printf '\033[36m[45.2]\033[0m %s\n' "$*"; }

healthy() { curl -fsS --noproxy '*' -m 2 "$ES_URL/_cluster/health" >/dev/null 2>&1; }

wait_health() {
  for _ in $(seq 1 90); do
    if healthy; then return 0; fi
    sleep 2
  done
  log "ES 90 秒内没起来，看日志：$CACHE/logs/"
  return 1
}

up() {
  if healthy; then
    log "复用已在 $ES_URL 运行的 ES"
  else
    if [ ! -x "$ES_HOME/bin/elasticsearch" ]; then
      log "下载 elasticsearch-$ES_VERSION（约 430MB，只需一次）"
      mkdir -p "$CACHE"
      curl -fL --noproxy '*' --progress-bar -o "$CACHE/es.tar.gz" \
        "https://artifacts.elastic.co/downloads/elasticsearch/elasticsearch-$ES_VERSION-darwin-aarch64.tar.gz"
      tar -xzf "$CACHE/es.tar.gz" -C "$CACHE"
    fi
    if [ ! -d "$ES_HOME/plugins/analysis-smartcn" ]; then
      log "安装 analysis-smartcn（中文词典分词，官方插件）"
      (cd "$ES_HOME" && ./bin/elasticsearch-plugin install --batch analysis-smartcn)
    fi
    log "启动 ES（单节点、关闭安全插件、1GB 堆）"
    ES_JAVA_OPTS="-Xms1g -Xmx1g" "$ES_HOME/bin/elasticsearch" \
      -Ediscovery.type=single-node \
      -Expack.security.enabled=false \
      -Ehttp.port="$PORT" \
      -Epath.data="$CACHE/data" -Epath.logs="$CACHE/logs" \
      >"$CACHE/es.out" 2>&1 &
    echo $! >"$PID_FILE"
    wait_health
  fi
  # 磁盘水位线高时 ES 会拒绝分配分片（索引一直 red），实验环境直接关掉
  curl -fsS --noproxy '*' -XPUT "$ES_URL/_cluster/settings" -H 'Content-Type: application/json' \
    -d '{"persistent":{"cluster.routing.allocation.disk.threshold_enabled":false}}' >/dev/null
  local used
  used=$(curl -fsS --noproxy '*' "$ES_URL/_cat/plugins?h=component" | tr -d ' ' | paste -sd, -)
  log "就绪：$ES_URL，插件 [$used]"
  case "$used" in
    *smartcn*) ;;
    *) log "警告：没装 analysis-smartcn，切分结果会和 corpus.json 对不上";;
  esac
}

demo() {
  if ! { mkdir -p "$(go env GOCACHE)" 2>/dev/null && [ -w "$(go env GOCACHE)" ]; }; then
    export GOCACHE="$ROOT/.cache/gocache"
  fi
  log "原理层：go run code/main.go（不依赖 ES）"
  (cd "$HERE/code" && go run .)
  log "生产层：go run es/main.go"
  (cd "$HERE/es" && ES_URL="$ES_URL" go run .)
}

down() {
  if [ -f "$PID_FILE" ]; then
    kill "$(cat "$PID_FILE")" 2>/dev/null || true
    rm -f "$PID_FILE"
    log "已停止"
  else
    log "没有本脚本记录的 ES 进程；如果是复用外部实例，请自行处理"
  fi
}

case "${1:-all}" in
  up) up ;;
  demo) demo ;;
  down) down ;;
  all) up; demo ;;
  *) echo "用法：$0 {up|demo|down|all}"; exit 2 ;;
esac
