#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
DIR="$(cd "$(dirname "$0")" && pwd)"
docker network create obs50 >/dev/null 2>&1 || true
docker rm -f vm50 prom1 prom2 promfed >/dev/null 2>&1 || true
docker run -d --name vm50 --network obs50 -p 8428:8428 victoriametrics/victoria-metrics:v1.127.0 -retentionPeriod=1d >/dev/null
docker run -d --name prom1 --network obs50 -p 9091:9090 -v "$DIR/prom1.yml:/etc/prometheus/prometheus.yml:ro" prom/prometheus:v3.5.0 >/dev/null
docker run -d --name prom2 --network obs50 -p 9092:9090 -v "$DIR/prom2.yml:/etc/prometheus/prometheus.yml:ro" prom/prometheus:v3.5.0 >/dev/null
docker run -d --name promfed --network obs50 -p 9093:9090 -v "$DIR/promfed.yml:/etc/prometheus/prometheus.yml:ro" prom/prometheus:v3.5.0 >/dev/null
for i in $(seq 1 40); do
  ok=1
  for u in http://127.0.0.1:9091/-/ready http://127.0.0.1:9092/-/ready http://127.0.0.1:9093/-/ready http://127.0.0.1:8428/health; do
    curl --noproxy '*' -fsS "$u" >/dev/null 2>&1 || { ok=0; break; }
  done
  [ "$ok" = 1 ] && break; sleep 0.5
done
