#!/usr/bin/env bash
# 在装有 git 与 docker 的机器上运行：准备一个临时 git 仓库提交 v1，再用 v2 覆盖，跑 buf breaking。
set -euo pipefail
ROOT=$(cd "$(dirname "$0")" && pwd)
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
cd "$TMP"
git init -q -b main
git config user.email test@example.com
git config user.name test
cp "$ROOT/proto/buf.yaml" .
cp "$ROOT/proto/v1/order.proto" .
git add . && git commit -qm v1
cp "$ROOT/proto/v2/order.proto" order.proto
set +e
docker run --rm -v "$TMP:/work" -w /work bufbuild/buf:1.76.0 breaking --against '.git#branch=main'
ec=$?
set -e
echo "BUF_EXIT=$ec"
