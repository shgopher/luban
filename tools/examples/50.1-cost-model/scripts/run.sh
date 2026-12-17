#!/usr/bin/env bash
# 50.1 生产版一键起：两个 Go 指标实例 + Prometheus 3.5.0 + VictoriaMetrics
set -euo pipefail
dir="$(cd "$(dirname "$0")/.." && pwd)"
cd "$dir"
mkdir -p .cache

go build -o .cache/svc ./service
./.cache/svc -addr :9101 > .cache/svc-low.log 2>&1 &
echo $! > .cache/svc-low.pid
./.cache/svc -addr :9102 -tenant-count 100 > .cache/svc-high.log 2>&1 &
echo $! > .cache/svc-high.pid
sleep 1

docker rm -f prom501 vm501 >/dev/null 2>&1 || true
docker volume rm prom501-data vm501-data >/dev/null 2>&1 || true
docker volume create prom501-data >/dev/null
docker volume create vm501-data >/dev/null

docker run -d --name prom501 \
  --add-host=host.docker.internal:host-gateway \
  -p 9090:9090 \
  -v "$dir/configs/prometheus.yml:/etc/prometheus/prometheus.yml:ro" \
  -v prom501-data:/prometheus \
  prom/prometheus:v3.5.0 \
  --config.file=/etc/prometheus/prometheus.yml \
  --storage.tsdb.path=/prometheus \
  --storage.tsdb.retention.time=15d \
  --storage.tsdb.retention.size=200GB >/dev/null

docker run -d --name vm501 \
  --add-host=host.docker.internal:host-gateway \
  -p 8428:8428 \
  -v "$dir/configs/victoriametrics-scrape.yml:/etc/promscrape.yml:ro" \
  -v vm501-data:/victoria-metrics-data \
  victoriametrics/victoria-metrics:v1.127.0 \
  -promscrape.config=/etc/promscrape.yml \
  -storageDataPath=/victoria-metrics-data \
  -retentionPeriod=15d >/dev/null

for i in $(seq 1 40); do
  curl -sf localhost:9090/-/ready >/dev/null 2>&1 && curl -sf localhost:8428/health >/dev/null 2>&1 && {
    echo "prometheus 9090 + victoriametrics 8428 ready"; exit 0; }
  sleep 0.5
done
echo "起不来，检查 docker logs prom501 / vm501" >&2; exit 1
