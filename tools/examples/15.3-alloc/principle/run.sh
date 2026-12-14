#!/bin/sh
# 原理版：不依赖任何中间件，go run 直接出分配次数。
set -eu
cd "$(dirname "$0")"
go run main.go | tee raw.txt
