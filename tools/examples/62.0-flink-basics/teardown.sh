#!/usr/bin/env bash
# 退：删容器、网络、卷，确认端口真的释放。镜像留着，下次不用重拉。
set -uo pipefail
cd "$(dirname "$0")"

docker rm -f flink-jobmanager flink-taskmanager 2>/dev/null || true
docker network rm flink-net 2>/dev/null || true
docker volume rm flink-ckp 2>/dev/null || true

echo "--- 还剩什么 ---"
docker ps -a --filter name=flink- --format '{{.Names}}' || true
ss -ltn | grep -E ':(8081|6123) ' || echo "8081 / 6123 已释放"
