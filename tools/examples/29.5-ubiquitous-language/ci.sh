#!/bin/sh
# CI 接入：命中即失败；灰度期把 STRICT=0 变成只报告，随时可退。
set -eu
cd "$(dirname "$0")"
STRICT="${STRICT:-1}"
DIR="${TERM_LINT_DIR:-production/fixture}"
CONF="${TERM_LINT_CONF:-production/terms.json}"

if [ "$STRICT" = "1" ]; then
  echo "> go run ./production -dir \"$DIR\" -config \"$CONF\""
  exec go run ./production -dir "$DIR" -config "$CONF"
fi

echo "> go run ./production -dir \"$DIR\" -config \"$CONF\" -dry-run"
exec go run ./production -dir "$DIR" -config "$CONF" -dry-run
