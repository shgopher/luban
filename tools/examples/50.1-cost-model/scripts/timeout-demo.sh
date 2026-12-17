#!/usr/bin/env bash
# 50.1 失败路径：起一个 20 万序列的实例，用 100ms 抓取超时观察 up=0 / context deadline exceeded
set -euo pipefail
dir="$(cd "$(dirname "$0")/.." && pwd)"
cd "$dir"
export PATH=/opt/homebrew/bin:$PATH
[ -x .cache/svc ] || go build -o .cache/svc ./service
./.cache/svc -addr :9103 -tenant-count 1000 > .cache/svc-200k.log 2>&1 &
echo $! > .cache/svc-200k.pid
sleep 3
echo "payload bytes: $(curl -s localhost:9103/metrics | wc -c | tr -d ' ')"
docker rm -f prom521 >/dev/null 2>&1 || true
docker run -d --name prom521 --add-host=host.docker.internal:host-gateway -p 9091:9090 \
  -v "$dir/configs/prometheus-timeout.yml:/etc/prometheus/prometheus.yml:ro" \
  prom/prometheus:v3.5.0 --config.file=/etc/prometheus/prometheus.yml >/dev/null
sleep 10
curl -s 'localhost:9091/api/v1/targets' | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]["activeTargets"][0]; print("health:", d["health"]); print("lastError:", d.get("lastError")); print("lastScrapeDuration:", d.get("lastScrapeDuration"))'
curl -s 'localhost:9091/api/v1/query?query=up' | python3 -c 'import json,sys; r=json.load(sys.stdin)["data"]["result"]; print("up=", r[0]["value"][1] if r else "empty")'
