#!/usr/bin/env bash
# 清理 68.7 生产版可能残留的容器与网络。
docker rm -f luban687-pg >/dev/null 2>&1 || true
docker network rm luban687-net >/dev/null 2>&1 || true