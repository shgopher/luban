#!/usr/bin/env bash
# 复现 66.10：先跑原理版（断网 Go 容器），再起 Redis 8.10.2 跑生产版
set -euo pipefail
export PATH="/usr/local/bin:/opt/homebrew/bin:$PATH"
HERE="$(cd "$(dirname "$0")" && pwd)"
docker run --rm --network none -v "$HERE/principle":/w -w /w golang:1.27.1-bookworm \
  sh -c 'gofmt -l main.go && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'

docker rm -f luban6610-redis >/dev/null 2>&1 || true
docker run -d --name luban6610-redis -p 127.0.0.1:16390:6379 redis:8.10.2 \
  redis-server --save '' --appendonly no >/dev/null
until docker exec luban6610-redis redis-cli ping >/dev/null 2>&1; do sleep 0.2; done
bash "$HERE/code/deploy_check.sh"
docker rm -f luban6610-redis >/dev/null 2>&1 || true
echo "== cleanup check =="
docker ps -a --format '{{.Names}}' | grep '^luban6610' || echo "no luban6610 containers"