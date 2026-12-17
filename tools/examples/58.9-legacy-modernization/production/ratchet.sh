#!/usr/bin/env bash
# 覆盖率棘轮：当前覆盖率 < coverage.baseline 就退出码 1（只许升，不许降）。
set -euo pipefail
cd "$(dirname "$0")"
base=$(cat coverage.baseline)
out=$(docker run --rm -v "$PWD/modern:/work" -w /work golang:1.27.1-bookworm sh -c 'go test -cover ./...' 2>&1)
echo "$out"
cur=$(echo "$out" | sed -n 's/.*coverage: \([0-9.]*\)% of statements.*/\1/p' | head -1)
echo "覆盖率基线 ${base}% / 当前 ${cur}%"
awk -v c="$cur" -v b="$base" 'BEGIN { if (c+0 < b+0) { print "棘轮拒绝：覆盖率下降，禁止合入"; exit 1 } else { print "棘轮通过：覆盖率没有下降"; } }'
