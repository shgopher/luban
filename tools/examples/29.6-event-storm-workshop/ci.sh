#!/bin/sh
# STRICT=1：有告警就拦截；STRICT=0：只报告不拦截。
set -eu
BIN=${BIN:-./bin/health}
WALL=${WALL:-./production/wall.tsv}
if [ "${STRICT:-1}" = "1" ]; then
  "$BIN" -wall "$WALL"
else
  "$BIN" -wall "$WALL" -dry-run
fi
