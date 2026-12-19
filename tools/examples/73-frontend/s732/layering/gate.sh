#!/bin/sh
# 分层门禁：domain 不许 import 上层 / 框架。用法：sh gate.sh <源码根>
ROOT="${1:-.}"
PATTERN='^import (androidx\.|android\.|okhttp3|retrofit2|com\.google\.gson|com\.example\.shop\.(data|presentation)\.)'
if grep -rnE "$PATTERN" "$ROOT/domain/" 2>/dev/null; then
  echo "FAIL: domain 依赖了上层/框架"
  exit 1
fi
echo "OK: domain clean (0 forbidden imports)"
