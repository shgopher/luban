#!/usr/bin/env bash
# CI 门禁：先让 Go 编译器查 import 可见性与包环，再跑规则检查器。
# 用法：bash production/ci.sh <源码目录> [规则文件] [冻结清单]
set -u

ROOT="${1:-fixture/good}"
RULES="${2:-rules.json}"
BASELINE="${3:-}"

echo "== go build $ROOT =="
(cd "$ROOT" && go build ./... 2>&1)
build_rc=$?
echo "go build rc=$build_rc"

echo "== gate =="
if [ -n "$BASELINE" ]; then
  go run ./production -root "$ROOT" -rules "$RULES" -baseline "$BASELINE"
else
  go run ./production -root "$ROOT" -rules "$RULES"
fi
gate_rc=$?
echo "gate rc=$gate_rc"

if [ "$build_rc" -eq 0 ] && [ "$gate_rc" -eq 0 ]; then
  echo "== CI: PASS =="
  exit 0
fi
echo "== CI: FAIL =="
exit 1
