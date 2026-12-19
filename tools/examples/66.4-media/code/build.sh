#!/usr/bin/env bash
# 编译 66.4 生产版实验二进制（输出到本目录，正文命令里的 ./s664-* 就是它们）
# 原理版无需编译：go run ./principle/signal 与 go run ./expD
set -euo pipefail
cd "$(dirname "$0")"
go build -o s664-turnserver ./turnserver
go build -o s664-expA ./expA
go build -o s664-expC ./expC
go build -o s664-expD ./expD
echo "built: s664-turnserver s664-expA s664-expC s664-expD"