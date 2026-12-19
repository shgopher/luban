#!/usr/bin/env bash
# 一键回滚：把 Envoy 的路由配置换成 100% v1（去掉 x-canary 定向规则），不重新构建模型服务。
set -euo pipefail
ROOT=${ROOT:-/root/luban643}
NET=${NET:-luban643-net}

chmod a+r "$ROOT/prod/envoy-rollback-100-0.yaml" 2>/dev/null || true
docker rm -f luban643-envoy >/dev/null 2>&1 || true
docker run -d --name luban643-envoy --network "$NET" -p 10000:10000 \
  -v "$ROOT/prod/envoy-rollback-100-0.yaml:/etc/envoy/envoy.yaml:ro" \
  envoyproxy/envoy:v1.33.0 -c /etc/envoy/envoy.yaml --log-level warn >/dev/null

# 等 Envoy 真正能把请求转到 v1（最多 10 秒）
for _ in $(seq 1 20); do
  if "$ROOT/bin/loadgen" -url http://127.0.0.1:10000/predict -n 1 2>/dev/null | grep -q 'status=map\[200:1\]'; then
    echo "rollback done: envoy 100% -> model_v1"
    exit 0
  fi
  sleep 0.5
done
echo "rollback failed: envoy not ready" >&2
exit 1