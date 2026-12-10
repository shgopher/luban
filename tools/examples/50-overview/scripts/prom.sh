#!/usr/bin/env bash
# 起一个干净的 Prometheus 3.5.0（每次删容器 = 全新 TSDB），抓本机 :9110。
set -euo pipefail
dir="$(cd "$(dirname "$0")/.." && pwd)"
docker rm -f prom50overview >/dev/null 2>&1 || true
docker run -d --name prom50overview \
  -p 9091:9090 \
  -v "$dir/configs/prometheus.yml:/etc/prometheus/prometheus.yml:ro" \
  prom/prometheus:v3.5.0 \
  --config.file=/etc/prometheus/prometheus.yml \
  --storage.tsdb.path=/prometheus >/dev/null
for i in $(seq 1 40); do
  if curl -sf localhost:9091/-/ready >/dev/null 2>&1; then
    echo "prometheus ready: http://127.0.0.1:9091"
    exit 0
  fi
  sleep 0.5
done
echo "prometheus 没起来：docker logs prom50overview" >&2
exit 1
