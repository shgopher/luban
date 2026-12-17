#!/usr/bin/env bash
# 59.1 生产版 · 可退演练：采集器只读 → 停掉就断开 → 重启恢复 → 整段下线只删自己的容器与网络。
# 前置：先跑过 production/run-remote.sh 与 production/failures.sh。
# 用法：bash production/rollback.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="${WORK:-/tmp/luban591}"
NET=luban591-net
PROM_PORT="${PROM_PORT:-19091}"

q() {
  curl -s --get "http://127.0.0.1:${PROM_PORT}/api/v1/query" --data-urlencode "query=$1" \
    | jq -r '.data.result[0].value[1] // "EMPTY"'
}
target() {
  curl -s "http://127.0.0.1:${PROM_PORT}/api/v1/targets" \
    | jq -r '.data.activeTargets[] | "\(.labels.job) health=\(.health)"'
}

{
  echo "### 1) 回退采集侧：停掉 exporter"
  docker stop luban591-exporter >/dev/null
  sleep 5
  echo "target: $(target)"
  echo "up = $(q 'up{job="dora"}')"
  echo "dora_deployment_frequency_per_week = $(q 'dora_deployment_frequency_per_week')"

  echo
  echo "### 2) 恢复：重新启动 exporter"
  docker start luban591-exporter >/dev/null
  sleep 6
  echo "target: $(target)"
  echo "dora_deployment_frequency_per_week = $(q 'dora_deployment_frequency_per_week')"

  echo
  echo "### 3) 整段下线：只删本轮自己的容器与网络（数据在 $WORK，未碰其他容器）"
  docker rm -f luban591-exporter luban591-prom >/dev/null
  docker network rm "$NET" >/dev/null
  echo "残留 luban591 容器：$(docker ps -a --format '{{.Names}}' | grep '^luban591-' || echo none)"
  echo "残留 luban591 网络：$(docker network ls --format '{{.Name}}' | grep '^luban591' || echo none)"
} | tee "$ROOT/production/raw/production-rollback.txt"