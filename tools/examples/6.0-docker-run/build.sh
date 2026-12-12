#!/bin/sh
# 在宿主机上把 Go 服务编成 linux/arm64 的静态二进制，再交给 docker build。
# 这样不必为了编译去拉 ~800 MB 的 golang 镜像（多阶段构建的做法见 6.4）。
set -eu
cd "$(dirname "$0")"
mkdir -p bin
cd src
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -X main.version=${VERSION:-1.0}" -o ../bin/server .
cd ..
ls -lh bin/server
