#!/usr/bin/env bash
# 只清理本轮创建的容器与临时编译产物；不删服务器共享基础镜像
set -uo pipefail
docker rm -f luban653-pg luban653-redis >/dev/null 2>&1 || true
rm -rf /tmp/quota653 /tmp/gocache
echo "剩余 luban653 容器："
docker ps -a --filter name=luban653 --format '{{.Names}}' | sed 's/^/  /'
echo "剩余 luban653 镜像："
docker images --format '{{.Repository}}:{{.Tag}}' | grep '^luban653' | sed 's/^/  /' || true
