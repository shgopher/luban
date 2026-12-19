#!/usr/bin/env bash
# 64.3 退场：删本轮容器、网络和临时工作目录，不动其它已有容器/镜像。
set -euo pipefail
ROOT=${ROOT:-/root/luban643}
NET=luban643-net

docker rm -f luban643-v1 luban643-v2 luban643-envoy luban643-v9-bad >/dev/null 2>&1 || true
docker network rm "$NET" >/dev/null 2>&1 || true

echo "--- 残留检查（应为空）---"
docker ps -a --filter name=luban643 --format '{{.Names}}'
docker network ls --filter name=luban643 --format '{{.Name}}'
if [ -d "$ROOT" ]; then
  rm -rf "$ROOT"
  echo "removed $ROOT"
fi
echo "teardown done"