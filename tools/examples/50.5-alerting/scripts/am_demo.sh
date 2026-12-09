#!/usr/bin/env bash
# 50.5 告警实验：按文件启动一个临时 Alertmanager，供分组 / 抑制 / 静默对照实验使用。
# 用法：am_demo.sh <端口> <配置文件> <容器名>
set -euo pipefail
cd "$(dirname "$0")/.."
port="$1"
cfg="$2"
name="$3"
docker rm -f "$name" >/dev/null 2>&1 || true
docker run -d --name "$name" -p "$port:9093" \
  -v "$PWD/alertmanager:/cfg" \
  prom/alertmanager:v0.28.1 \
  --config.file="/cfg/$cfg" --storage.path=/tmp/am --web.listen-address=:9093 >/dev/null
for _ in $(seq 1 30); do
  if curl -sf "http://127.0.0.1:$port/-/ready" >/dev/null; then
    echo "alertmanager $name ready on :$port ($cfg)"
    exit 0
  fi
  sleep 0.3
done
echo "alertmanager $name failed to start" >&2
exit 1
