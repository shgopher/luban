#!/usr/bin/env bash
# 双写迁移实验：起 Collector（dualwrite.yaml），跑两种埋点，看两个后端各自收到什么。
set -euo pipefail
cd "$(dirname "$0")/.."

IMAGE=otel/opentelemetry-collector-contrib:0.121.0
DATA="$PWD/.cache/data"
mkdir -p "$DATA"
docker rm -f otel509 >/dev/null 2>&1 || true

docker run -d --name otel509 \
  -p 4318:4318 -p 8888:8888 \
  -v "$PWD/configs/otel/dualwrite.yaml:/etc/otelcol/config.yaml:ro" \
  -v "$DATA:/data" \
  "$IMAGE" --config=/etc/otelcol/config.yaml >/dev/null

# 等 4318 起来（最多 20 秒）
for _ in $(seq 1 20); do
  if curl -sf -o /dev/null http://127.0.0.1:8888/metrics; then break; fi
  sleep 1
done

echo "== 1) 新埋点（OTel SDK，新属性名）=="
go run . -sdk=otlp -n 3
echo
echo "== 2) 老埋点（旧属性名 http.method）=="
go run ./legacy
echo
echo "== 3) 等 batch 刷盘（timeout 2s）=="
sleep 4
docker cp otel509:/data/legacy.jsonl "$DATA/legacy.jsonl"
docker cp otel509:/data/new.jsonl "$DATA/new.jsonl"
echo "legacy.jsonl 行数: $(wc -l < "$DATA/legacy.jsonl" | tr -d ' ')"
echo "new.jsonl    行数: $(wc -l < "$DATA/new.jsonl" | tr -d ' ')"
