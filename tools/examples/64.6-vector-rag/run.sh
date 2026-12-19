#!/usr/bin/env bash
# 一键验证：principle（Go 容器）+ bench（Go 容器）+ production（Qdrant 容器）。
# 用法：在远程 Ubuntu 上执行 ./run.sh，结束后执行 ./teardown.sh。
set -euo pipefail
cd "$(dirname "$0")"

echo "=== 环境 ==="
uname -srvm
docker --version
go version || true

echo "=== 原理版：golang:1.27.1-bookworm，无网络 ==="
docker run --rm --network none -v "$PWD":/w -w /w/principle golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'

echo "=== 基准：golang:1.27.1-bookworm ==="
docker run --rm --network none -v "$PWD":/w -w /w/bench golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go run main.go'

echo "=== 生产版：Qdrant v1.12.4 ==="
docker rm -f luban646-qdrant >/dev/null 2>&1 || true
docker run -d --name luban646-qdrant --memory 512m --cpus 1 \
  -p 127.0.0.1:16333:6333 qdrant/qdrant:v1.12.4
for i in $(seq 1 30); do
  if curl -sf http://127.0.0.1:16333/healthz >/dev/null; then
    echo "qdrant 就绪：第 ${i} 秒"; break
  fi
  sleep 1
done
bash production/demo.sh