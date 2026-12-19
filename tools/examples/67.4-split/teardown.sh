#!/bin/bash
# 清理本轮创建的容器与匿名数据卷（不删除共享镜像）。
docker rm -fv luban674s-mysql >/dev/null 2>&1 || true
docker ps -a --format '{{.Names}} {{.Image}}' | grep luban674s-mysql || echo "luban674s-mysql cleanup: none"
docker volume ls --format '{{.Name}}' | grep -E '^[0-9a-f]{64}$' | head -0 || true
