#!/usr/bin/env bash
# teardown.sh：清掉本次实验创建的容器、网络与卷（只认 luban765 前缀）
set -uo pipefail
for c in luban765-pg1 luban765-pg2 luban765-pg2-boot luban765-go; do
  docker rm -f "$c" >/dev/null 2>&1 || true
done
docker network rm luban765-net >/dev/null 2>&1 || true
for v in luban765-pg1data luban765-pg2data; do
  docker volume rm "$v" >/dev/null 2>&1 || true
done
echo "teardown done: remaining luban765 containers=$(docker ps -a --format '{{.Names}}' | grep -c '^luban765' || true) volumes=$(docker volume ls --format '{{.Name}}' | grep -c '^luban765' || true)"