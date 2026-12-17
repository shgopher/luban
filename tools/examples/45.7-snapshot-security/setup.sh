#!/usr/bin/env bash
# 45.7 实验环境：Elasticsearch 8.15.3 单节点，开启安全（自动生成 TLS 证书）+ 快照仓库目录
set -euo pipefail
export PATH=/opt/homebrew/bin:$PATH
mkdir -p /tmp/es457-backup && rm -rf /tmp/es457-backup/* && chmod 777 /tmp/es457-backup
docker rm -f es457 >/dev/null 2>&1 || true
docker volume rm es457-data >/dev/null 2>&1 || true
docker run -d --name es457 -p 127.0.0.1:9201:9200 \
  -e discovery.type=single-node \
  -e ELASTIC_PASSWORD='LubanPass123!' \
  -e 'path.repo=/backup' \
  -e 'ES_JAVA_OPTS=-Xms512m -Xmx512m' \
  -v es457-data:/usr/share/elasticsearch/data \
  -v /tmp/es457-backup:/backup \
  docker.elastic.co/elasticsearch/elasticsearch:8.15.3
for i in $(seq 1 90); do
  if curl -k --noproxy '*' -sf -u elastic:'LubanPass123!' https://127.0.0.1:9201/ >/dev/null 2>&1; then
    curl -k --noproxy '*' -sS -u elastic:'LubanPass123!' 'https://127.0.0.1:9201/_cluster/health?wait_for_status=yellow&timeout=60s'; echo; exit 0
  fi
  sleep 2
done
echo "ES 安全实例未就绪"; docker logs --tail 30 es457; exit 1
