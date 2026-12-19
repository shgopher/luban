#!/usr/bin/env bash
# 删除本示例的容器与网络，确认端口释放。
set -u
docker rm -f spark612-master spark612-worker >/dev/null 2>&1 || true
docker network rm spark612-net >/dev/null 2>&1 || true
docker ps -a --filter name=spark612 --format '{{.Names}} {{.Status}}'
echo "teardown done"
