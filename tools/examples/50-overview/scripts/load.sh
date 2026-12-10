#!/usr/bin/env bash
# 持续打下单流量（8 并发），默认 30 秒；服务端每 33 个请求注入 1 个慢请求（约 3%）。
# 用法: scripts/load.sh [秒数]
set -euo pipefail
dur="${1:-30}"
end=$(( $(date +%s) + dur ))
for i in $(seq 1 8); do
  (
    while [ "$(date +%s)" -lt "$end" ]; do
      curl -s -o /dev/null "http://127.0.0.1:9110/checkout?user=u-$i" || true
    done
  ) &
done
wait
echo "loaded ${dur}s"
