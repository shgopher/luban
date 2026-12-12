#!/usr/bin/env bash
# 在远程 Linux 上用固定版本启动 ClickHouse；容器名带 444 前缀，避免碰到共享服务器上的其它实验。
set -euo pipefail

IMAGE=clickhouse/clickhouse-server:24.8.14.39
NAME=luban444-ch

docker pull "$IMAGE"
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" \
  --memory=1200m --memory-swap=3g \
  --ulimit nofile=262144:262144 \
  -p 18123:8123 -p 19000:9000 \
  "$IMAGE" >/dev/null

for _ in $(seq 1 60); do
  if curl --noproxy '*' -s http://127.0.0.1:18123/ping | grep -q 'Ok'; then break; fi
  sleep 1
done
echo -n 'ping: '
curl --noproxy '*' -s http://127.0.0.1:18123/ping
echo
docker exec "$NAME" clickhouse-client --query "SELECT version()"
