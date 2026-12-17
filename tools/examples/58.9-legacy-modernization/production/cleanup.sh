#!/usr/bin/env bash
# 清理本轮创建的全部远端资源（只删 luban589- 前缀）。
docker rm -f luban589-legacy luban589-modern luban589-edge >/dev/null 2>&1 || true
docker network rm luban589-net >/dev/null 2>&1 || true
docker rmi -f luban589-legacy:1.0 luban589-modern:1.0 >/dev/null 2>&1 || true
docker ps -a --format '{{.Names}}' | grep -c '^luban589' || true
docker images --format '{{.Repository}}:{{.Tag}}' | grep -c '^luban589' || true
