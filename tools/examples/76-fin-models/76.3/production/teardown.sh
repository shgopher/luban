#!/usr/bin/env bash
set -euo pipefail
docker rm -f luban763-pg >/dev/null 2>&1 || true
echo "已删除容器 luban763-pg；共享镜像 postgres:16-alpine 与 golang:1.27.1-bookworm 未删除。"