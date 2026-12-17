#!/usr/bin/env bash
# 清理本轮创建的容器 / 网络 / 本地二进制；不触碰服务器上其它容器和镜像
set -uo pipefail
cd "$(dirname "$0")"
docker rm -f luban601-pg >/dev/null 2>&1 || true
docker network rm luban601-net >/dev/null 2>&1 || true
rm -f gate
docker ps -a --format '{{.Names}}' | grep -c '^luban601-' || true
docker network ls --format '{{.Name}}' | grep -c '^luban601-' || true