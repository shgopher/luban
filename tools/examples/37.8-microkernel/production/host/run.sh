#!/bin/sh
# 一键构建 .so 并运行；--fallback 演示可退。所有命令在仓库示例区根目录执行。
set -e
cd "$(dirname "$0")/../.."

echo "=== go 版本（插件必须与宿主同版本同模块）==="
go version

echo "=== 构建三个 .so ==="
go build -buildmode=plugin -o production/plugins/email.so ./production/plugins/email
go build -buildmode=plugin -o production/plugins/bad.so   ./production/plugins/bad
go build -buildmode=plugin -o production/plugins/boom.so  ./production/plugins/boom
echo "built: email.so bad.so boom.so"

echo "=== 正常运行 ==="
go run ./production/host

echo "=== 可退：PLUGINS_ENABLED=off 走内置兜底 ==="
PLUGINS_ENABLED=off go run ./production/host
