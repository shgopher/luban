#!/usr/bin/env bash
# 清理本节创建的容器、镜像、临时工作目录，并确认无残留。
set -euo pipefail
WORK="${WORK:-/tmp/luban644-work}"

docker ps -aq --filter name=luban644- | xargs -r docker rm -f >/dev/null 2>&1 || true
docker rmi luban644-py:1.0 >/dev/null 2>&1 || true
rm -rf "$WORK"
echo "--- 残留检查"
echo "containers with prefix luban644-: $(docker ps -a --format '{{.Names}}' | grep -c '^luban644' || true)"
echo "images with prefix luban644: $(docker images --format '{{.Repository}}:{{.Tag}}' | grep -c '^luban644' || true)"
[ -d "$WORK" ] && echo "workdir still exists: $WORK" || echo "workdir removed: $WORK"
