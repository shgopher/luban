#!/bin/sh
# 在临时 git 仓库里提交 v1，再用 v2 覆盖，跑 buf breaking。
# 用法（在 production 目录）：
#   docker run --rm --entrypoint sh -v "$PWD":/src -w /src bufbuild/buf:1.76.0 /src/run-buf.sh
set -eu
rm -rf /tmp/bufrepo
mkdir -p /tmp/bufrepo
cd /tmp/bufrepo
git init -q -b main
git config user.email test@example.com
git config user.name test
cp /src/proto/buf.yaml .
cp /src/proto/v1/order.proto .
git add . && git commit -qm v1
cp /src/proto/v2/order.proto order.proto
set +e
buf breaking --against '.git#branch=main'
ec=$?
set -e
echo "BUF_EXIT=$ec"
exit 0