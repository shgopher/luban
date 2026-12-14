#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

echo "=== 260-1 两笔账（手算对齐） ==="
go run ./principle

echo "=== 260-2 依赖方向：go list 打印源码 import ==="
go list -f '{{.ImportPath}} -> {{join .Imports " "}}' ./domain ./usecase ./infra/db1 ./infra/db2 ./direct/service

echo "=== 260-3 换实现：两个组装点真跑，业务文件相同 ==="
go run ./cmd/db1
go run ./cmd/db2

echo "=== 260-4 直连版真跑（换实现要改业务文件） ==="
go run ./direct/cmd

echo "=== 260-5 静态检查 ==="
go vet ./...
