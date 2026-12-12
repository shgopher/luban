#!/usr/bin/env bash
# 清理 45.0 实验环境；只动本实验的 es450 容器与 es450-data 数据卷。
set -uo pipefail

systemctl stop es450-host >/dev/null 2>&1 || true
systemctl reset-failed es450-host >/dev/null 2>&1 || true
docker stop es450 >/dev/null 2>&1 || true
docker rm es450 >/dev/null 2>&1 || true
docker volume rm es450-data >/dev/null 2>&1 || true
if ss -ltn | grep -q ':9200 '; then
  echo '警告：9200 仍被监听'
  ss -ltn | grep ':9200 '
else
  echo '9200 已释放'
fi
