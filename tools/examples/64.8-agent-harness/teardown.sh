#!/usr/bin/env bash
# 64.8 示例退场：删本轮创建的镜像、临时工作目录与调试期留下的 Go 缓存卷，并打印残留检查。
set -uo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
RAW="$ROOT/raw"
WORK="${WORK:-/tmp/luban648-work}"
{
  docker ps -aq --filter name=luban648- | xargs -r docker rm -f 2>&1 || true
  docker rmi luban648-harness:1.0 2>&1 || true
  docker rmi luban648-py:1.0 2>&1 || true
  docker volume rm luban648-gomod luban648-gocache 2>&1 || true
  rm -rf "$WORK"
  echo "--- 剩余 luban648 容器（应为空）:"
  docker ps -a --filter name=luban648 --format '{{.Names}} {{.Status}}'
  echo "--- 剩余 luban648 镜像（应为空）:"
  docker images --format '{{.Repository}}:{{.Tag}}' | grep '^luban648' || true
  echo "--- 剩余 luban648 卷（应为空）:"
  docker volume ls --format '{{.Name}}' | grep '^luban648' || true
  echo "--- 工作目录（应不存在）:"
  ls -d "$WORK" 2>&1 || true
} 2>&1 | tee "$RAW/08-teardown.txt"
