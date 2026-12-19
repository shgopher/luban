#!/bin/bash
# 一键复跑 66.5 原理版 + 生产版（需要 Docker）
set -euo pipefail
cd "$(dirname "$0")"

echo "== 1/2 原理版（golang:1.27.1-bookworm, --network none）=="
docker run --rm --network none -v "$PWD/principle":/w -w /w golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'

echo "== 2/2 生产版（redis:8.10.2）=="
docker rm -f luban665-redis >/dev/null 2>&1 || true
docker run -d --name luban665-redis -p 127.0.0.1:16385:6379 redis:8.10.2 \
  redis-server --save '' --appendonly no
trap 'docker rm -f luban665-redis >/dev/null 2>&1 || true' EXIT
for i in $(seq 1 50); do
  docker exec luban665-redis redis-cli ping >/dev/null 2>&1 && break
  sleep 0.2
done
docker run --rm --network host -v "$PWD/code":/w -w /w redis:8.10.2 \
  bash -c 'bash deploy_check.sh'