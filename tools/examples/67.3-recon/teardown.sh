#!/bin/bash
# 清理本轮 67.3 创建的容器与模块缓存卷（不删共享镜像 mysql:8.4.3 / golang:1.27.1-bookworm）
docker rm -f luban673-mysql >/dev/null 2>&1 || true
docker rm -f luban673-go >/dev/null 2>&1 || true
docker volume rm luban673-gomod >/dev/null 2>&1 || true
docker volume rm luban673-gocache >/dev/null 2>&1 || true
docker ps -a --format '{{.Names}} {{.Image}}' | grep luban673 || echo "luban673 cleanup: none"
docker volume ls --format '{{.Name}}' | grep luban673 || echo "luban673 volumes: none"