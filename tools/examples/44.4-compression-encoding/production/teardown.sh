#!/usr/bin/env bash
# 实验结束或数据写坏时执行：先删库，再删容器；不影响同机其它实验。
set -uo pipefail
docker exec luban444-ch clickhouse-client --query "DROP DATABASE IF EXISTS luban444" >/dev/null 2>&1 || true
docker rm -f luban444-ch >/dev/null 2>&1 || true
echo 'luban444 已清理'
