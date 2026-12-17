#!/usr/bin/env bash
# 只删本轮容器，不动公共镜像（postgres:16-alpine 还有别的任务在用）和其他任务的容器
set -euo pipefail
docker rm -f luban595-pg >/dev/null 2>&1 || true
echo "cleaned: luban595-pg removed; left luban595 containers: $(docker ps -aq --filter name=luban595 | wc -l)"