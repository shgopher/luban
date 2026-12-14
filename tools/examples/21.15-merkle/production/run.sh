#!/bin/sh
# 生产版演示：seed → verify → tamper → verify → restore → verify → dry-run → bad-auth
# DSN 由环境变量 LUBAN2215_DSN 提供，脚本本身不含密码。
set -u
export GOCACHE=${GOCACHE:-$PWD/../../../.cache/gocache}
BIN=${TMPDIR:-/tmp}/luban2215-prod
go build -o "${BIN}" . || exit 1

step() {
  printf '\n### ./prod %s\n' "$1"
  "${BIN}" "$1" 2>&1
  printf 'rc=%s\n' "$?"
}

step seed
step verify
step tamper
step verify
step restore
step verify
step dry-run
step bad-auth
