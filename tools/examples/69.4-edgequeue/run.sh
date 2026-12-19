#!/usr/bin/env bash
# 一键重跑 69.4 两层示例；容器均 --rm，SQLite 数据全在容器内 /tmp，不落宿主盘。
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p raw
GO_IMG=${GO_IMG:-golang:1.27.1-bookworm}
SQL_IMG=${SQL_IMG:-alpine:3.20}

echo "== 1/2 原理版：gofmt + go vet + go test -race -v + bench（$GO_IMG）"
docker run --rm -v "$PWD":/w -w /w "$GO_IMG" bash -c \
  'gofmt -l .; go vet ./...; go test -race -v ./...; go test -run "^$" -bench . -benchtime 500x -count 5' \
  | tee raw/rerun-principle.txt

echo "== 2/2 生产版：SQLite outbox 六个场景（$SQL_IMG）"
docker run --rm -v "$PWD":/w -w /w "$SQL_IMG" sh -c \
  'apk add --no-cache sqlite >/dev/null && sh prod/verify.sh' \
  | tee raw/rerun-prod.txt

echo "完成。原始回显：raw/rerun-principle.txt、raw/rerun-prod.txt"