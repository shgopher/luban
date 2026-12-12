#!/usr/bin/env bash
# 原理版：把 .proto 编成 Go 结构体，再看 proto3 实际写出的字节。
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
export PATH=/opt/go1.27.1/bin:/root/go/bin:$PATH
cd "$ROOT"

echo '$ protoc --version'
protoc --version
echo '$ protoc -I proto --go_out=gen --go_opt=paths=source_relative proto/hello.proto'
protoc -I proto --go_out=gen --go_opt=paths=source_relative proto/hello.proto
echo '(no output means success)'
echo '$ go run .'
go run .
