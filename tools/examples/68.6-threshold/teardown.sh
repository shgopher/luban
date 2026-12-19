#!/usr/bin/env bash
# 清理 68.6 生产版可能残留的容器与网络。
docker rm -f luban686-app luban686-redis >/dev/null 2>&1 || true
docker network rm luban686-net >/dev/null 2>&1 || true