#!/usr/bin/env bash
# 退：删 luban623-* 的容器、网络、卷和派生镜像；基础镜像保留，下次不用重拉。
set -uo pipefail
cd "$(dirname "$0")"

docker rm -f luban623-jm luban623-tm luban623-tm2 2>/dev/null || true
docker network rm luban623-net 2>/dev/null || true
docker volume rm luban623-ckp 2>/dev/null || true
docker rmi flink-state:1.20.6 2>/dev/null || true

echo "--- 还剩什么 ---"
docker ps -a --format '{{.Names}}' | grep -E '^luban623-' || echo "无 luban623-* 容器"
docker volume ls --format '{{.Name}}' | grep -E '^luban623-' || echo "无 luban623-* 卷"
docker network ls --format '{{.Name}}' | grep -E '^luban623-' || echo "无 luban623-* 网络"