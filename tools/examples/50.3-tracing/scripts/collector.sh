#!/usr/bin/env bash
# 起一个 Collector；配置由参数决定（dev|head|tail）。
# 落地文件写在容器内 /data，跑完用 docker cp 取出来 —— macOS 上 bind mount 的文件
# 列表可能滞后，cp 出来最稳。
set -euo pipefail
cfg="${1:?用法: scripts/collector.sh dev|head|tail}"
dir="$(cd "$(dirname "$0")/.." && pwd)"
docker rm -f otel503 >/dev/null 2>&1 || true
mkdir -p "$dir/.cache/data"
docker run -d --name otel503 \
  -v "$dir/configs/otel/$cfg.yaml:/etc/otelcol/config.yaml:ro" \
  -v "$dir/.cache/data:/data" \
  -p 4318:4318 -p 8888:8888 \
  otel/opentelemetry-collector-contrib:0.121.0 --config=/etc/otelcol/config.yaml >/dev/null
for i in $(seq 1 30); do
  if curl -sf localhost:8888/metrics >/dev/null 2>&1; then echo "collector($cfg) ready"; exit 0; fi
  sleep 0.5
done
echo "collector 没起来：docker logs otel503" >&2; exit 1
