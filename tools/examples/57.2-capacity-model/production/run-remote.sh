#!/usr/bin/env bash
# 在装有 Docker 的 Linux 机器上，从 57.2-capacity-model/ 目录执行：
#   bash production/run-remote.sh
# 说明：脚本会新建/清理名为 luban572-* 的容器和 luban572-net 网络；
#       跑完后不会自动删除容器，方便复查；确认结束再执行文件末尾注释里的清理命令。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NET=luban572-net

# 0 准备网络，清掉同名旧容器
docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
docker rm -f luban572-app luban572-prom >/dev/null 2>&1 || true
mkdir -p "$ROOT/gocache" "$ROOT/raw"
chmod -R a+rX "$ROOT"

# 1 编译并启动被测服务：容器内 4 个连接、每次查询 20ms
#    按 Little 定律，连接池天花板 = 4 / 0.02s = 200 QPS
cd "$ROOT/production/app"
docker run --rm -v "$PWD":/src -w /src -e CGO_ENABLED=0 \
  golang:1.27.1-bookworm go build -o /src/order-svc main.go
docker run -d --name luban572-app --network "$NET" --cpus 0.5 -m 256m \
  -p 127.0.0.1:18081:8080 -v "$PWD":/app -w /app alpine:3.20 ./order-svc >/dev/null

# 2 启动 Prometheus v2.55.1，每 2 秒抓一次 /metrics
cd "$ROOT/production/prometheus"
docker run -d --name luban572-prom --network "$NET" -p 127.0.0.1:19090:9090 \
  -v "$PWD":/etc/prometheus:ro prom/prometheus:v2.55.1 \
  --config.file=/etc/prometheus/prometheus.yml --storage.tsdb.path=/prometheus \
  --storage.tsdb.retention.time=1h >/dev/null
sleep 5
curl -sf http://127.0.0.1:18081/healthz >/dev/null

# 3 k6 v0.57.0 开环压测；同时每 2 秒采一次容器 CPU/内存
START=$(date +%s)
( for i in $(seq 1 30); do
    echo "$(date +%s) $(docker stats --no-stream --format '{{.CPUPerc}} {{.MemUsage}} {{.NetIO}}' luban572-app)"
    sleep 2
  done ) > "$ROOT/raw/production-dockerstats.txt" &
STATS_PID=$!
cd "$ROOT/production/k6"
docker run --rm --network "$NET" -v "$PWD":/scripts -w /scripts --memory 256m \
  grafana/k6:0.57.0 run load.js | tee "$ROOT/raw/production-k6.txt"
END=$(date +%s)
kill "$STATS_PID" 2>/dev/null || true

# 4 从 Prometheus 查峰值与 120 秒平均（在压测结束时刻取值）
q() { curl -s --get http://127.0.0.1:19090/api/v1/query --data-urlencode "query=$1" --data-urlencode "time=$2" | jq -r '.data.result[0].value[1]'; }
PEAK=$(q 'max_over_time((sum(rate(http_requests_total[10s])))[2m:2s])' "$END")
AVG=$(q 'sum(rate(http_requests_total[120s]))' "$END")
REJ=$(q 'max_over_time((sum(rate(order_rejected_total[10s])))[2m:2s])' "$END")
OK=$(q 'max_over_time((sum(rate(http_requests_total[10s])) - sum(rate(order_rejected_total[10s])))[2m:2s])' "$END")
echo "PEAK=$PEAK AVG=$AVG REJECTED_PEAK=$REJ SUCCESS_PEAK=$OK END=$END" | tee "$ROOT/raw/production-prom.txt"

# 5 用真实峰值跑容量模型（这里 CPU/内存/带宽的“单节点可承受 QPS”由实测外推，见 README）
cd "$ROOT/production/model"
docker run --rm -v "$PWD":/w -v "$ROOT/gocache":/root/.cache/go-build -w /w \
  golang:1.27.1-bookworm go run main.go -peak "$PEAK" | tee "$ROOT/raw/production-model.txt"

# 6 收尾（确认看完输出后手动执行）：
# docker rm -f luban572-app luban572-prom
# docker network rm luban572-net
# rm -rf "$ROOT/gocache" "$ROOT/production/app/order-svc"