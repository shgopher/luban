#!/usr/bin/env bash
# 一键复跑 68.7 原理版 + 生产版（需要 Docker）。
set -euo pipefail
cd "$(dirname "$0")"

GO_IMAGE="${GO_IMAGE:-golang:1.27.1-bookworm}"

echo "== 1/2 原理版（$GO_IMAGE，--network none）=="
docker run --rm --network none -v "$PWD":/w -w /w/principle "$GO_IMAGE" \
  sh -c 'gofmt -l . ; GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'

echo
echo "== 2/2 生产版（postgres:16-alpine + psql）=="
bash production/deploy_check.sh