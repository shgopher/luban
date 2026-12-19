#!/usr/bin/env bash
# 退场：只清理由本轮创建的 luban647-* 容器、llama.cpp 镜像和工作目录。
set -euo pipefail
WORK=${WORK:-/tmp/luban647-work}
IMAGE=${IMAGE:-ghcr.io/ggml-org/llama.cpp:server-v1.2.0}

docker rm -f luban647-llama luban647-missing >/dev/null 2>&1 || true
docker rmi "$IMAGE" >/dev/null 2>&1 || true
rm -rf "$WORK"

echo "== 残留检查 =="
echo -n "luban647 容器: "; docker ps -a --format '{{.Names}}' | grep '^luban647' || echo "(无)"
echo -n "luban.cpp 镜像: "; docker images --format '{{.Repository}}:{{.Tag}}' | grep 'llama.cpp' || echo "(无)"
echo -n "工作目录: "; [ -d "$WORK" ] && echo "$WORK 仍存在" || echo "$WORK 已删除"
echo -n "磁盘剩余: "; df -h / | awk 'NR==2{print $4}'