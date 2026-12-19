#!/usr/bin/env bash
# 75.3 增补节 特殊品类仓储 示例：原理版（纯 Go）
set -uo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$DIR"
mkdir -p raw

GO=(docker run --rm -v "$DIR:/src" -v /tmp/luban753-gocache:/tmp/gocache -w /src -e GOCACHE=/tmp/gocache golang:1.27.1-bookworm)

{
  echo "== 环境 =="
  uname -srm
  docker version --format 'Docker {{.Server.Version}}'
  echo -n "Go: "; "${GO[@]}" go version
} > raw/00-env.txt 2>&1

echo "[1/1] 原理版：混放矩阵 + 冷链温控暴露 + 大件计费重"
"${GO[@]}" bash -c 'gofmt -l principle; go vet ./principle && go run ./principle' \
  > raw/01-principle.txt 2>&1

rm -rf /tmp/luban753-gocache
echo "完成：raw/00-env.txt、raw/01-principle.txt"