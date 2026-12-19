#!/usr/bin/env bash
# 退场：删本轮容器、临时文件；镜像按需保留/删除（默认删本轮拉的 qdrant 镜像）。
set -euo pipefail
docker rm -f luban646-qdrant >/dev/null 2>&1 || true
rm -f /tmp/luban646-body.json
docker rmi qdrant/qdrant:v1.12.4 >/dev/null 2>&1 || true
echo "已删除容器 luban646-qdrant、临时文件 /tmp/luban646-body.json、镜像 qdrant/qdrant:v1.12.4"
docker ps -a --format '{{.Names}}' | grep -E 'luban646' || echo "无残留 luban646 容器"