#!/usr/bin/env bash
set -euo pipefail

# 在远程 Linux 主机上执行（示例目录已放到 /root/luban683-20261218）：
#   bash /root/luban683-20261218/68.3-feature-prod/run-remote.sh
ROOT=${ROOT:-/root/luban683-20261218}
IMG_GO=${IMG_GO:-golang:1.27.1-bookworm}
IMG_REDIS=${IMG_REDIS:-redis:7.4.12-alpine}
NET=luban683-net
REDIS=luban683-redis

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
docker run --rm --name luban683-go --network "$NET" \
  -v "$ROOT/68.3-feature-prod":/work -w /work -v "$ROOT/gocache":/gocache -e GOCACHE=/gocache "$IMG_GO" gofmt -l .

echo "=== go vet ==="
docker run --rm --name luban683-go --network "$NET" \
  -v "$ROOT/68.3-feature-prod":/work -w /work -v "$ROOT/gocache":/gocache -e GOCACHE=/gocache "$IMG_GO" go vet ./...

echo "=== go run ==="
docker run --rm --name luban683-go --network "$NET" \
  -v "$ROOT/68.3-feature-prod":/work -w /work -v "$ROOT/gocache":/gocache -e GOCACHE=/gocache "$IMG_GO" \
  go run . -addr "$REDIS:6379"
