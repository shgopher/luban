#!/usr/bin/env bash
# 64.2 示例退场：删本轮创建的容器、镜像、临时工作目录
set -uo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
WORK="${WORK:-/tmp/luban642-work}"
RAW="$ROOT/raw"
{
  for c in luban642-bento luban642-bento-off luban642-bento-over luban642-bento-v2 luban642-bento-v1 luban642-bento-bad; do
    docker rm -f "$c" 2>&1 || true
  done
  docker rmi luban642-py:1.0 2>&1 || true
  rm -rf "$WORK"
  echo "--- 剩余 luban642 容器（应为空）:"
  docker ps -a --filter name=luban642 --format '{{.Names}} {{.Status}}'
  echo "--- 剩余 luban642 镜像（应为空）:"
  docker images --format '{{.Repository}}:{{.Tag}}' | grep '^luban642' || true
} 2>&1 | tee "$RAW/teardown.txt"
