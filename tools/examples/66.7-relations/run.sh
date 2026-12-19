#!/usr/bin/env bash
# 复现 66.7 两层演示：先跑原理版（断网 Go 容器），再跑生产版（Redis 8.10.2 容器）
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
docker run --rm --network none -v "$HERE/principle":/w -w /w golang:1.27.1-bookworm \
  sh -c 'gofmt -l main.go && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'

docker rm -f luban667-redis >/dev/null 2>&1 || true
docker run -d --name luban667-redis -p 127.0.0.1:16387:6379 redis:8.10.2 \
  redis-server --save '' --appendonly no >/dev/null
until docker exec luban667-redis redis-cli ping >/dev/null 2>&1; do sleep 0.2; done
docker run --rm --network host -v "$HERE/code":/w -w /w redis:8.10.2 bash deploy_check.sh
docker rm -f luban667-redis >/dev/null 2>&1 || true

echo "== cleanup check =="
docker ps -a --format '{{.Names}}' | grep '^luban667' || echo "no luban667 containers"