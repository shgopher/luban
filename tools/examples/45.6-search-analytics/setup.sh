#!/usr/bin/env bash
# 45.6 / 45.7 共用实验环境：Elasticsearch 8.15.3 单节点，关安全（安全测试单独起 es457）
set -euo pipefail
export PATH=/opt/homebrew/bin:$PATH
NAME=es456
IMAGE=docker.elastic.co/elasticsearch/elasticsearch:8.15.3
mkdir -p /tmp/es456-backup && chmod 777 /tmp/es456-backup
docker rm -f es456 >/dev/null 2>&1 || true
docker volume rm es456-data >/dev/null 2>&1 || true
docker run -d --name es456 -p 127.0.0.1:9200:9200 \
  -e discovery.type=single-node \
  -e 'ES_JAVA_OPTS=-Xms512m -Xmx512m' \
  -e xpack.security.enabled=false \
  -v es456-data:/usr/share/elasticsearch/data \
  "$IMAGE"
for i in $(seq 1 60); do
  if curl --noproxy '*' -sf http://127.0.0.1:9200/ >/dev/null 2>&1; then
    curl --noproxy '*' -sS 'http://127.0.0.1:9200/_cluster/health?wait_for_status=yellow&timeout=60s'; echo; exit 0
  fi
  sleep 2
done
echo "ES 未就绪"; docker logs --tail 20 es456; exit 1
