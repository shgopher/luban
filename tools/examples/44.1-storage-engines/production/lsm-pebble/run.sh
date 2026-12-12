#!/usr/bin/env bash
# 生产版 LSM：真实 Pebble v1.1.5。前置：Go 1.21+，能访问 proxy.golang.org。
set -e
cd "$(dirname "$0")"
GOFLAGS="-p=1" go run . 2>&1 | tee ../../raw/pebble-lsm-full.txt
