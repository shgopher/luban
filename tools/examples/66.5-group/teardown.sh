#!/bin/bash
# 清理本轮创建的容器（不删除共享镜像）
docker rm -f luban665-redis >/dev/null 2>&1 || true
docker ps -a --format '{{.Names}} {{.Image}}' | grep luban665 || echo "luban665 cleanup: none"