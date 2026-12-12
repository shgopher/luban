#!/bin/bash
# 生产版一键跑：在远程 Ubuntu 上执行 main.go，量三种放大。
# 前置：go 1.24+；$GOMODCACHE 里已有 pebble v1.1.5（首次需 go mod download）。
set -e
cd "$(dirname "$0")"
export GOFLAGS="-p=1"   # 1 核 1.9G 机器限制编译并行，防 OOM
go run main.go 2>&1 | tee /root/luban445/prod-out.txt
