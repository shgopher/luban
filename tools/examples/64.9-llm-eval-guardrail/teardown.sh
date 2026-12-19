#!/usr/bin/env bash
# 64.9 示例退场：删本轮创建的临时目录（容器都是 --rm，跑完即删）
set -uo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
WORK="${WORK:-/tmp/luban649-work}"
RAW="$ROOT/raw"
{
  rm -rf "$WORK"
  echo "--- 剩余 luban649 容器（应为空）:"
  docker ps -a --filter name=luban649 --format '{{.Names}} {{.Status}}' || true
  echo "--- 剩余 luban649 镜像（应为空）:"
  docker images --format '{{.Repository}}:{{.Tag}}' | grep '^luban649' || true
  echo "--- WORK 目录（应为空）:"
  [ -e "$WORK" ] && echo "$WORK 仍存在" || echo "$WORK 已删除"
} 2>&1 | tee "$RAW/teardown.txt"