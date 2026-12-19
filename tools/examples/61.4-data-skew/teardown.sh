#!/usr/bin/env bash
# 容器都是 --rm，正常退出即删除；这里兜底清理同名残留容器。
set -u
docker rm -f luban614-prod luban614-baseline >/dev/null 2>&1 || true
echo "luban614 容器已清理（镜像保留，按需 docker rmi 删除）"
