#!/usr/bin/env bash
# 清掉本轮容器、网络、镜像（不动其他任务）
set -euo pipefail
docker rm -f luban586-nginx backend-a backend-b backend-c >/dev/null 2>&1 || true
docker network rm luban586-net >/dev/null 2>&1 || true
docker rmi -f luban586-backend:1.0 >/dev/null 2>&1 || true
echo "cleaned: luban586 containers/network/image removed"
