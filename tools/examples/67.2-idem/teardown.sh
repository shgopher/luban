#!/usr/bin/env bash
# 清理 67.2 生产版验证创建的容器与临时目录；只删 luban672- 前缀自己的资源
set -uo pipefail
docker rm -f luban672-mysql >/dev/null 2>&1 || true
rm -rf /tmp/luban672-race.* 2>/dev/null || true
echo "removed container luban672-mysql and temp race dirs"
docker ps -a --format '{{.Names}}' | grep -i luban672 || echo "no luban672 containers left"