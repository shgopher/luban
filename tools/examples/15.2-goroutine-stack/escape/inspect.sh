#!/usr/bin/env bash
# 15.2 逃逸判定：同一变量放在栈上还是搬到堆上，用 go build -m 的真实判定回显。
set -u
cd "$(dirname "$0")" || exit 1
GO111MODULE=off go tool compile -m=1 -o /dev/null escape.go 2>&1 |
  grep -E 'escape.go:[0-9]+:.*(escapes to heap|moved to heap|does not escape)' |
  sed 's|^.*escape.go:|L|'
