#!/usr/bin/env bash
# 起一个干净的 Prometheus 3.5.0（每次删容器 = 每次全新 TSDB）。
# 用法: scripts/prom.sh prometheus.yml|prometheus-leak.yml|prometheus-relabel.yml
set -euo pipefail
cfg="${1:?用法: scripts/prom.sh <config 文件名>}"
dir="$(cd "$(dirname "$0")/.." && pwd)"
docker rm -f prom504 >/dev/null 2>&1 || true
docker run -d --name prom504 \
  -p 9090:9090 \
  -v "$dir/configs/prometheus/$cfg:/etc/prometheus/prometheus.yml:ro" \
  -v "$dir/configs/prometheus/rules.yml:/etc/prometheus/rules.yml:ro" \
  prom/prometheus:v3.5.0 \
  --config.file=/etc/prometheus/prometheus.yml \
  --storage.tsdb.path=/prometheus \
  --web.enable-lifecycle >/dev/null
for i in $(seq 1 40); do
  if curl -sf localhost:9090/-/ready >/dev/null 2>&1; then
    echo "prometheus ready: $cfg"
    exit 0
  fi
  sleep 0.5
done
echo "prometheus 没起来：docker logs prom504" >&2
exit 1
