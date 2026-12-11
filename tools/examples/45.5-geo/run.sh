#!/usr/bin/env bash
# 45.5 地理空间检索的实验编排：三套真实组件 + 一份原理版。
#
#   ./run.sh up         # 起 Redis 8.10.2(:6391) + 单节点 Elasticsearch 8.15.3(:9241) + PostGIS 容器(:5546)
#   ./run.sh principle  # 原理版：go run .，无外部依赖，先跑这个
#   ./run.sh redis      # 生产版之一：Redis GEO 八步，贴原始回显
#   ./run.sh es         # 生产版之二：ES geo_point，距离查询 / 排序 / 三条失败路径
#   ./run.sh pg         # 生产版之三：PostGIS，GiST 索引与 EXPLAIN，单位坑
#   ./run.sh all        # up + 三层全跑
#   ./run.sh down       # 停掉本脚本起的东西（容器一并删）
#
# 环境变量：PORT_REDIS(6391) PORT_ES(9241) PG_PORT(5546) ES_VERSION(8.15.3)
# 复用仓库里已有的 .cache/es/elasticsearch-8.15.3（45.2/45.3 已经下过，不用再下 430MB）。
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." && pwd)"
PORT_REDIS="${PORT_REDIS:-6391}"
PORT_ES="${PORT_ES:-9241}"
PG_PORT="${PG_PORT:-5546}"
ES_VERSION="${ES_VERSION:-8.15.3}"
CACHE="${CACHE:-$ROOT/.cache/455}"
ES_HOME="${ES_HOME:-$ROOT/.cache/es/elasticsearch-$ES_VERSION}"
PG_NAME="luban455-pg"

log() { printf '\033[36m[45.5]\033[0m %s\n' "$*"; }

up() {
  mkdir -p "$CACHE/redis" "$CACHE/es"

  if redis-cli -p "$PORT_REDIS" PING >/dev/null 2>&1; then
    log "复用已在跑的 Redis（:$PORT_REDIS）"
  else
    log "起 Redis（:$PORT_REDIS，数据目录 $CACHE/redis，不落盘）"
    redis-server --port "$PORT_REDIS" --dir "$CACHE/redis" --save "" --appendonly no \
      --daemonize yes --logfile "$CACHE/redis/redis.log"
    sleep 1
  fi
  redis-cli -p "$PORT_REDIS" PING

  if curl -fsS --noproxy '*' -m 2 "http://127.0.0.1:$PORT_ES/" >/dev/null 2>&1; then
    log "复用已在跑的 Elasticsearch（:$PORT_ES）"
  else
    if [ ! -x "$ES_HOME/bin/elasticsearch" ]; then
      log "没找到 $ES_HOME —— 先跑 45.2/45.3 的 run.sh up 把 ES 下来，或自己装；这里跳过 ES"
    else
      log "起单节点 Elasticsearch $ES_VERSION（:$PORT_ES，heap 512m）"
      ES_JAVA_OPTS="-Xms512m -Xmx512m" "$ES_HOME/bin/elasticsearch" \
        -Ecluster.name=luban455 \
        -Enode.name=geo-node \
        -Ediscovery.type=single-node \
        -Expack.security.enabled=false \
        -Ehttp.port="$PORT_ES" \
        -Etransport.port="$((PORT_ES + 100))" \
        -Epath.data="$CACHE/es/data" \
        -Epath.logs="$CACHE/es/logs" \
        -Enetwork.host=127.0.0.1 \
        >"$CACHE/es/node.out" 2>&1 &
      echo $! >"$CACHE/es/node.pid"
      for _ in $(seq 1 60); do
        if curl -fsS --noproxy '*' -m 2 "http://127.0.0.1:$PORT_ES/" >/dev/null 2>&1; then break; fi
        sleep 2
      done
      # 本机磁盘常年高水位，不关掉 ES 会拒绝分配分片
      curl -fsS --noproxy '*' -XPUT "http://127.0.0.1:$PORT_ES/_cluster/settings" \
        -H 'Content-Type: application/json' \
        -d '{"persistent":{"cluster.routing.allocation.disk.threshold_enabled":false}}' >/dev/null
    fi
  fi

  if docker ps --filter "name=$PG_NAME" --format '{{.Names}}' | grep -q "$PG_NAME"; then
    log "复用已在跑的 PostGIS 容器（$PG_NAME）"
  else
    log "起 PostGIS 16-3.4 容器（:$PG_PORT）"
    docker run -d --name "$PG_NAME" -p "$PG_PORT:5432" \
      -e POSTGRES_PASSWORD=luban455 -e POSTGRES_DB=geo postgis/postgis:16-3.4 >/dev/null
    for _ in $(seq 1 60); do
      if docker exec "$PG_NAME" psql -U postgres -d geo -tAc "select 1" >/dev/null 2>&1; then break; fi
      sleep 1
    done
  fi
  docker exec "$PG_NAME" psql -U postgres -d geo -tAc "select postgis_version();"
}

principle() {
  log "原理版：编码 / 9 格邻居 / 召回 / 编码序（不依赖任何外部组件）"
  (cd "$HERE/code" && go run .)
}

redis() {
  log "生产版之一：Redis GEO"
  (cd "$HERE/prod/redis" && REDIS_ADDR="127.0.0.1:$PORT_REDIS" go run .)
}

es() {
  log "生产版之二：Elasticsearch geo_point"
  (cd "$HERE/prod/es" && ES_URL="http://127.0.0.1:$PORT_ES" go run .)
}

pg() {
  log "生产版之三：PostGIS（psql 直接跑，为了看 EXPLAIN 计划）"
  docker exec -i "$PG_NAME" psql -U postgres -d geo -q -v ON_ERROR_STOP=0 < "$HERE/prod/pg/queries.sql"
}

down() {
  if [ -f "$CACHE/es/node.pid" ]; then
    kill "$(cat "$CACHE/es/node.pid")" 2>/dev/null || true
    rm -f "$CACHE/es/node.pid"
    log "已停止 Elasticsearch"
  fi
  redis-cli -p "$PORT_REDIS" SHUTDOWN NOSAVE >/dev/null 2>&1 || true
  log "已停止 Redis"
  docker rm -f "$PG_NAME" >/dev/null 2>&1 || true
  log "已删除 PostGIS 容器"
}

case "${1:-all}" in
  up) up ;;
  principle) principle ;;
  redis) redis ;;
  es) es ;;
  pg) pg ;;
  down) down ;;
  all) up; principle; redis; es; pg ;;
  *)
    echo "用法: $0 {up|principle|redis|es|pg|all|down}" >&2
    exit 1
    ;;
esac
