#!/usr/bin/env bash
# 45.4 产品对比的实验编排：同一台机器上同时起 Elasticsearch 8.15.3、OpenSearch 2.17.1、Solr 9.7.0。
#
#   ./run.sh up       # 起三个产品（ES 9520 / OpenSearch 9521 / Solr 9522），已运行则复用
#   ./run.sh license  # 打印三个发行包自带的 LICENSE 文件头几行
#   ./run.sh demo     # 跑 cmp/main.go：版本 → 分数 → 接口 → 向量 → 别名 → 对账
#   ./run.sh fail     # 三条失败路径：字段爆炸、落错接口、knn 少一个开关
#   ./run.sh down     # 停掉容器与 ES 进程
#   ./run.sh all      # up + license + demo + fail
#
# 为什么要三个都起：这三个产品的差别大多在「外壳」上（许可证、分布式协调、运维接口），
# 只看文档看不出差别，只有把同一条请求分别打到三个端口上，才能看到谁回 200、谁回 400。
#
# 环境变量：ES_PORT(9520) OS_PORT(9521) SOLR_PORT(9522) ES_VERSION(8.15.3)
# ES 走官方 tar 包（复用 45.2 / 45.3 已下载的 .cache/es/elasticsearch-8.15.3，不再下一遍 430MB）；
# OpenSearch 与 Solr 走 Docker，因为 OpenSearch 不提供 macOS 的 tar 包。
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." && pwd)"
ES_PORT="${ES_PORT:-9520}"
OS_PORT="${OS_PORT:-9521}"
SOLR_PORT="${SOLR_PORT:-9522}"
ES_VERSION="${ES_VERSION:-8.15.3}"
ES_HOME="${ES_HOME:-$ROOT/.cache/es/elasticsearch-$ES_VERSION}"
CACHE="$ROOT/.cache/es454"
OS_IMAGE="opensearchproject/opensearch:2.17.1"
SOLR_IMAGE="solr:9.7.0"

log() { printf '\033[36m[45.4]\033[0m %s\n' "$*"; }
alive() { curl -fsS --noproxy '*' -m 2 "$1" >/dev/null 2>&1; }

wait_for() { # $1=url $2=名字
  for _ in $(seq 1 90); do
    if alive "$1"; then return 0; fi
    sleep 2
  done
  log "$2 在 180 秒内没起来"
  return 1
}

up_es() {
  if alive "http://127.0.0.1:$ES_PORT/"; then
    log "复用 Elasticsearch（127.0.0.1:${ES_PORT}）"
    return 0
  fi
  if [ ! -x "$ES_HOME/bin/elasticsearch" ]; then
    log "缺 ${ES_HOME}，先跑 45.2 或 45.3 的 run.sh up 下载一次"
    return 1
  fi
  mkdir -p "$CACHE"
  log "启动 Elasticsearch ${ES_VERSION}：port=${ES_PORT} heap=512m（本机内存紧，只为实验）"
  ES_JAVA_OPTS="-Xms512m -Xmx512m" "$ES_HOME/bin/elasticsearch" \
    -Ecluster.name=luban454 -Enode.name=es454 -Ediscovery.type=single-node \
    -Expack.security.enabled=false -Ehttp.port="$ES_PORT" \
    -Ecluster.routing.allocation.disk.threshold_enabled=false \
    -Epath.data="$CACHE/data" -Epath.logs="$CACHE/logs" -Enetwork.host=127.0.0.1 \
    >"$CACHE/es.out" 2>&1 &
  echo $! >"$CACHE/es.pid"
  wait_for "http://127.0.0.1:$ES_PORT/" "Elasticsearch" || return 1
}

up_os() {
  if alive "http://127.0.0.1:$OS_PORT/"; then
    log "复用 OpenSearch（127.0.0.1:${OS_PORT}）"
    return 0
  fi
  docker rm -f os454 >/dev/null 2>&1 || true
  log "启动 OpenSearch 2.17.1（容器 os454，端口 ${OS_PORT}）"
  docker run -d --name os454 -p "$OS_PORT:9200" \
    -e discovery.type=single-node \
    -e DISABLE_SECURITY_PLUGIN=true \
    -e DISABLE_INSTALL_DEMO_CONFIG=true \
    -e OPENSEARCH_JAVA_OPTS="-Xms512m -Xmx512m" \
    "$OS_IMAGE" >/dev/null
  wait_for "http://127.0.0.1:$OS_PORT/" "OpenSearch" || return 1
}

up_solr() {
  if alive "http://127.0.0.1:$SOLR_PORT/solr/admin/info/system?wt=json"; then
    log "复用 Solr（127.0.0.1:${SOLR_PORT}）"
  else
    docker rm -f solr454 >/dev/null 2>&1 || true
    log "启动 Solr 9.7.0（容器 solr454，端口 ${SOLR_PORT}）"
    docker run -d --name solr454 -p "$SOLR_PORT:8983" "$SOLR_IMAGE" >/dev/null
    wait_for "http://127.0.0.1:$SOLR_PORT/solr/admin/info/system?wt=json" "Solr" || return 1
  fi
  # 建一个 core 与两个字段（Solr 的 schema 要先声明字段，默认不自动建）
  if ! alive "http://127.0.0.1:$SOLR_PORT/solr/fp/admin/ping"; then
    log "建 core fp 与字段 title / id"
    docker exec solr454 solr create -c fp >/dev/null 2>&1
    curl -s --noproxy '*' -XPOST -H 'Content-Type: application/json' \
      "http://127.0.0.1:$SOLR_PORT/solr/fp/schema" \
      -d '{"add-field":{"name":"title","type":"text_general","stored":true}}' >/dev/null
  fi
}

license() {
  echo "== Elasticsearch $ES_VERSION 发行包里的 LICENSE.txt（前 4 行）=="
  head -4 "${ES_HOME}/LICENSE.txt"
  echo "== Elasticsearch LICENSE.txt 里与「托管服务」直接相关的那一段 =="
  grep -A4 '^## Limitations' "${ES_HOME}/LICENSE.txt" | head -8
  echo
  echo "== OpenSearch 2.17.1 容器里的 LICENSE.txt（前 4 行）=="
  docker exec os454 head -4 /usr/share/opensearch/LICENSE.txt
  echo
  echo "== Solr 9.7.0 容器里的 LICENSE.txt（前 4 行）=="
  docker exec solr454 head -4 /opt/solr/LICENSE.txt
}

down() {
  docker rm -f os454 solr454 >/dev/null 2>&1 || true
  if [ -f "$CACHE/es.pid" ]; then
    kill "$(cat "$CACHE/es.pid")" 2>/dev/null || true
    rm -f "$CACHE/es.pid"
  fi
  log "已停：os454 / solr454 / Elasticsearch"
}

cmd="${1:-demo}"
case "$cmd" in
  up)      up_es; up_os; up_solr ;;
  license) license ;;
  demo)    cd "$HERE/cmp" && ES_PORT="$ES_PORT" OS_PORT="$OS_PORT" SOLR_PORT="$SOLR_PORT" go run . ;;
  fail)    cd "$HERE/cmp" && ES_PORT="$ES_PORT" OS_PORT="$OS_PORT" SOLR_PORT="$SOLR_PORT" go run . fail ;;
  down)    down ;;
  all)     up_es; up_os; up_solr; license; (cd "$HERE/cmp" && ES_PORT="$ES_PORT" OS_PORT="$OS_PORT" SOLR_PORT="$SOLR_PORT" go run .); (cd "$HERE/cmp" && ES_PORT="$ES_PORT" OS_PORT="$OS_PORT" SOLR_PORT="$SOLR_PORT" go run . fail) ;;
  *)       echo "用法：$0 {up|license|demo|fail|down|all}"; exit 1 ;;
esac
