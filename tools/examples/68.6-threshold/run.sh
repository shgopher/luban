#!/usr/bin/env bash
# 一键复跑 68.6 原理版 + 仿真版 + 生产版（需要 Docker）。
set -euo pipefail
cd "$(dirname "$0")"

GO_IMAGE="${GO_IMAGE:-golang:1.27.1-bookworm}"

echo "== 1/3 原理版（$GO_IMAGE，--network none）=="
docker run --rm --network none -v "$PWD":/w -w /w "$GO_IMAGE" \
  sh -c 'GO111MODULE=on go vet ./principle && go run ./principle'

echo "== 2/3 仿真版（$GO_IMAGE，--network none）=="
docker run --rm --network none -v "$PWD":/w -w /w "$GO_IMAGE" \
  sh -c 'GO111MODULE=on go vet ./sim && go run ./sim'

echo "== 3/3 生产版（redis:7.4.12-alpine + $GO_IMAGE）=="
bash production/deploy_check.sh