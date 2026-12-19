#!/usr/bin/env bash
# 76.2 增补：渠道路由 → 分渠道清算 示例一键复现（纯 Go）
set -uo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$DIR"
mkdir -p raw
{
  echo "== 环境 =="
  uname -srm
  docker version --format 'Docker {{.Server.Version}}'
  echo -n "Go: "
  docker run --rm -v "$DIR:/src" -v /tmp/luban762-gocache:/tmp/gocache -w /src -e GOCACHE=/tmp/gocache golang:1.27.1-bookworm \
    bash -c 'export PATH=$PATH:/usr/local/go/bin; go version; gofmt -l .; go vet . && go run .'
} > raw/01-channel-clearing.txt 2>&1
rm -rf /tmp/luban762-gocache
echo "完成：raw/01-channel-clearing.txt"
