#!/usr/bin/env bash
# 一条命令复现原理版与生产版。需要本机有 Docker，且已有对应镜像（或能拉取）。
set -euo pipefail
cd "$(dirname "$0")"

echo "== 1. 原理版：golang:1.27.1-bookworm，无网络 =="
docker run --rm --network none -v "$PWD:/work:ro" -w /work/principle golang:1.27.1-bookworm \
  sh -c 'go version && gofmt -l . && GO111MODULE=off go run .'

echo
echo "== 2. 生产版：nginx:1.26-alpine + Go 设备端代理 =="
bash prod/deploy_check.sh