#!/usr/bin/env bash
# 在远程 Docker 网络里运行门禁：./gate.sh [--warn-only]
set -uo pipefail
cd "$(dirname "$0")"

DSN="postgres://postgres:luban601@luban601-pg:5432/platform?sslmode=disable"
docker run --rm --network luban601-net -v "$PWD":/work -w /work \
  alpine:3.20 /work/gate -dsn "$DSN" "$@"
echo "exit=$?"