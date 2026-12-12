#!/usr/bin/env bash
# 退场：停并删两个容器、删网络，确认 7077/8080/8081 释放。
set -u
cd "$(dirname "$0")"
docker rm -f spark-master spark-worker >/dev/null 2>&1
docker network rm spark-net >/dev/null 2>&1
echo "容器与网络已删除。"
for p in 7077 8080 8081; do
  if ss -ltn 2>/dev/null | grep -q ":$p "; then
    echo "$p 仍被占用"
  else
    echo "$p 已释放"
  fi
done
