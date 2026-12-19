#!/usr/bin/env bash
# 删除本示例创建的容器与数据卷；共享基础镜像 redis:7.4.12-alpine / golang:1.27.1-bookworm 保留。
set -u
docker rm -f luban685-redis luban685-ephemeral >/dev/null 2>&1 || true
docker volume rm luban685-data >/dev/null 2>&1 || true
echo "luban685 containers: $(docker ps -a --filter name=luban685 --format '{{.Names}}' | wc -l | tr -d ' ')"
echo "luban685 volumes: $(docker volume ls --filter name=luban685 --format '{{.Name}}' | wc -l | tr -d ' ')"