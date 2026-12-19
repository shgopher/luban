#!/usr/bin/env bash
# 清理 63.2 示例创建的资源（容器、数据目录、本地编译产物）。
set -euo pipefail
ROOT=$(cd "$(dirname "$0")" && pwd)
docker rm -f luban632-qdrant >/dev/null 2>&1 || true
rm -rf /tmp/luban632-qdrant-storage "$ROOT/.bin"
echo "luban632-qdrant container, storage and .bin removed"
