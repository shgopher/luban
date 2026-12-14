#!/usr/bin/env bash
# 15.12 的四道闸门；报告模式默认不阻塞，STRICT_SEMANTICS=1 转硬门禁。
set -uo pipefail
cd "$(dirname "$0")"

STRICT=${STRICT_SEMANTICS:-0}

check() {
  name=$1
  shift
  out=$("$@" 2>&1)
  rc=$?
  if [ -n "$out" ]; then
    printf '%s\n' "$out"
  fi
  if [ "$STRICT" = "1" ] && { [ "$rc" -ne 0 ] || [ -n "$out" ]; }; then
    printf 'FAIL: %s produced diagnostics\n' "$name" >&2
    exit 1
  fi
}

check vet go vet ./...
check shadow shadow ./...
check fieldalignment fieldalignment ./...
go test ./... || exit 1

if [ "${RUN_DEADLOCK_DEMO:-0}" = "1" ]; then
  go test -run '^TestStringerDeadlockCaughtByTimeout$' -timeout 1s . || exit 1
fi
