#!/usr/bin/env bash
# 清理：进程 + 容器。示例包不写宿主机持久化目录。
set -euo pipefail
pkill -f 'service -addr :921' 2>/dev/null || true
docker rm -f luban506-prom luban506-grafana >/dev/null 2>&1 || true
echo "cleaned"
