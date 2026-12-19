#!/usr/bin/env bash
# 退：删本轮容器与网络，确认端口释放。基础镜像与派生镜像按需保留（下次不用重拉）。
set -uo pipefail
cd "$(dirname "$0")"

docker rm -f luban622-jobmanager luban622-taskmanager >/dev/null 2>&1 || true
docker network rm luban622-net >/dev/null 2>&1 || true

echo "--- 还剩什么 ---"
docker ps -a --filter name=luban622- --format '{{.Names}}' || true
if command -v lsof >/dev/null 2>&1; then
  if lsof -nP -iTCP:8081 -sTCP:LISTEN >/dev/null 2>&1; then echo "8081 仍被占用"; else echo "8081 已释放"; fi
elif command -v ss >/dev/null 2>&1; then
  if ss -ltn | grep -q ':8081 '; then echo "8081 仍被占用"; else echo "8081 已释放"; fi
else
  echo "跳过 8081 检查（本机没有 lsof / ss）"
fi
