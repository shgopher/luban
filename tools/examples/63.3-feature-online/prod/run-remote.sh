#!/usr/bin/env bash
set -euo pipefail

# 在远程 Linux 主机上执行（示例目录已放到 /root/luban633-20261218）：
#   bash /root/luban633-20261218/prod/run-remote.sh
ROOT=${ROOT:-/root/luban633-20261218}
IMG_GO=${IMG_GO:-golang:1.27.1-bookworm}
IMG_REDIS=${IMG_REDIS:-redis:7-alpine}
NET=luban633-net
REDIS=luban633-redis

docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
docker rm -f "$REDIS" >/dev/null 2>&1 || true

echo "=== 启动 Redis（可抄：关持久化、限 128MB、只淘汰带 TTL 的 key）==="
docker run -d --rm --name "$REDIS" --network "$NET" --memory 256m \
  "$IMG_REDIS" redis-server --save "" --appendonly no \
  --maxmemory 128mb --maxmemory-policy volatile-lru >/dev/null

for _ in $(seq 1 50); do
  if docker exec "$REDIS" redis-cli ping 2>/dev/null | grep -q PONG; then break; fi
  sleep 0.2
done
docker exec "$REDIS" redis-cli INFO server | grep -E '^(redis_version|os|tcp_port):'

echo
echo "=== gofmt -l . ==="
mkdir -p "$ROOT/gocache"
docker run --rm --name luban633-go --network "$NET" \
  -v "$ROOT/prod":/work -w /work -v "$ROOT/gocache":/gocache -e GOCACHE=/gocache "$IMG_GO" gofmt -l .

echo "=== go vet ==="
docker run --rm --name luban633-go --network "$NET" \
  -v "$ROOT/prod":/work -w /work -v "$ROOT/gocache":/gocache -e GOCACHE=/gocache "$IMG_GO" \
  sh -c 'GO111MODULE=off go vet main.go && echo "go vet OK"'

echo "=== go run ==="
docker run --rm --name luban633-go --network "$NET" \
  -v "$ROOT/prod":/work -w /work -v "$ROOT/gocache":/gocache -e GOCACHE=/gocache "$IMG_GO" \
  sh -c 'GO111MODULE=off go run main.go -addr luban633-redis:6379'