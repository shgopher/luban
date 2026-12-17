#!/usr/bin/env bash
# 在远程 Ubuntu 的 Docker 里跑原理版：固定 Go 1.27.1，先查格式再运行。
set -uo pipefail
IMG=golang:1.27.1-bookworm
docker run --rm -v "$PWD":/app -w /app -e GO111MODULE=off "$IMG" \
  sh -c 'go version; echo "--- gofmt ---"; gofmt -l .; echo "--- go run ---"; go run main.go'
echo "exit=$?"