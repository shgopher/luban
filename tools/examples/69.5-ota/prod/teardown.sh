#!/usr/bin/env bash
# 删除本示例创建的容器与 docker 网络；共享基础镜像 nginx:1.26-alpine / golang:1.27.1-bookworm 保留。
set -u
docker rm -f luban695-nginx >/dev/null 2>&1 || true
docker network rm luban695-net >/dev/null 2>&1 || true
echo "luban695 containers: $(docker ps -a --filter name=luban695 --format '{{.Names}}' | wc -l | tr -d ' ')"
echo "luban695 networks: $(docker network ls --filter name=luban695 --format '{{.Name}}' | wc -l | tr -d ' ')"