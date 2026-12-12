#!/bin/sh
# 安全门禁：默认阻断；SECURITY_GATE=report-only 时只打印、不阻断。
# 前置：把 $(go env GOPATH)/bin 放进 PATH。
set -u
cd "$(dirname "$0")/.."

mode=${SECURITY_GATE:-block}
rc=0

echo "[1/2] gosec v2.30.0 (SAST)"
gosec -fmt=text ./production/... || rc=1
echo
echo "[2/2] govulncheck v1.11.0 (SCA)"
govulncheck ./production || rc=1
echo

if [ "$mode" = "report-only" ]; then
  echo "SECURITY_GATE=report-only: 发现已打印，进程返回 0。"
  exit 0
fi

echo "SECURITY_GATE=block: 只要有工具返回非 0，合并就被拦住。"
exit "$rc"
