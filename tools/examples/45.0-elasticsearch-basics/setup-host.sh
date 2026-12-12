#!/usr/bin/env bash
# 这台共享 Linux 服务器上的外部脚本会定期 Docker kill 所有容器，
# 所以实测改用「从镜像拷出同版本发行包 + systemd 托管」的 host 进程。
# 版本仍然是 8.15.3、插件仍然是 analysis-smartcn，与正文的 Docker 命令等价。
set -uo pipefail

IMAGE=docker.elastic.co/elasticsearch/elasticsearch:8.15.3
UNIT=es450-host

echo "== 清掉旧服务与旧目录 =="
systemctl stop "$UNIT" >/dev/null 2>&1 || true
systemctl reset-failed "$UNIT" >/dev/null 2>&1 || true
docker rm -f es450-extract >/dev/null 2>&1 || true
rm -rf /opt/es450 /var/lib/es450-data /var/log/es450

echo "== 从镜像拷出 Elasticsearch 发行包 =="
docker create --name es450-extract "$IMAGE" >/dev/null
mkdir -p /opt/es450
docker cp es450-extract:/usr/share/elasticsearch/. /opt/es450/
docker rm -f es450-extract >/dev/null

id elasticsearch >/dev/null 2>&1 || useradd -r -m -d /home/elasticsearch elasticsearch
mkdir -p /var/lib/es450-data /var/log/es450

echo "== 装中文分词插件 =="
(cd /opt/es450 && ES_JAVA_OPTS='-Djava.security.egd=file:/dev/./urandom' \
  bin/elasticsearch-plugin install --batch analysis-smartcn)
chown -R elasticsearch:elasticsearch /opt/es450 /var/lib/es450-data /var/log/es450
/opt/es450/bin/elasticsearch-plugin list

echo "== 用 systemd 起服务（端口只绑回环） =="
systemd-run --unit="$UNIT" --description='ES 45 demo host process' \
  --property=User=elasticsearch --property=Group=elasticsearch \
  --property=Restart=on-failure \
  /usr/bin/env ES_JAVA_OPTS='-Xms512m -Xmx512m' \
  /opt/es450/bin/elasticsearch \
  -Ediscovery.type=single-node \
  -Expack.security.enabled=false \
  -Ehttp.host=127.0.0.1 -Ehttp.port=9200 \
  -Epath.data=/var/lib/es450-data -Epath.logs=/var/log/es450

echo "== 等 9200 稳定响应 =="
ok=0
for i in $(seq 1 90); do
  if curl --noproxy '*' -sf 'http://127.0.0.1:9200/' >/dev/null 2>&1; then
    ok=$((ok + 1))
    if [ "$ok" -ge 3 ]; then
      echo "9200 连续 3 次响应，等待第 ${i} 次探测"
      break
    fi
  else
    ok=0
  fi
  sleep 3
done
curl --noproxy '*' -sS 'http://127.0.0.1:9200/_cluster/health?pretty'
