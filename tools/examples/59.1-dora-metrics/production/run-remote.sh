#!/usr/bin/env bash
# 59.1 生产版：真实 git 仓库 + dora_exporter + Prometheus v2.55.1。
# 在装有 Docker 的 Linux 机器上，于 59.1-dora-metrics/ 目录执行：
#   bash production/run-remote.sh
# 只新建自己的容器 luban591-exporter / luban591-prom 与网络 luban591-net，不动其他容器。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="${WORK:-/tmp/luban591}"
NET=luban591-net
PROM_PORT="${PROM_PORT:-19091}"
EXP_PORT="${EXP_PORT:-19101}"
IMG=golang:1.27.1-bookworm

mkdir -p "$WORK" "$ROOT/production/raw"
docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
docker rm -f luban591-exporter luban591-prom >/dev/null 2>&1 || true

# 1 造真仓库：golang 镜像自带 git；120 个提交的时间戳来自 testdata/commits.tsv
docker run --rm -v "$ROOT":/work:ro -v "$WORK":/out -w /work \
  "$IMG" sh production/seed-repo.sh /out | tee "$ROOT/production/raw/seed.txt"

# 2 编译 exporter（静态二进制；跑在同一个镜像里，因为要调 git）
GO_CACHE="${GO_CACHE:-$WORK/gocache}"
mkdir -p "$GO_CACHE"
docker run --rm -v "$ROOT":/work -v "$WORK":/out -v "$GO_CACHE":/gc -w /work \
  -e CGO_ENABLED=0 -e GOCACHE=/gc \
  "$IMG" go build -o /out/dora_exporter ./production

# 3 起 exporter 与 Prometheus
docker run -d --name luban591-exporter --network "$NET" \
  -p "127.0.0.1:${EXP_PORT}:9101" \
  -v "$WORK":/data:ro -v "$WORK/dora_exporter":/dora_exporter:ro \
  "$IMG" /dora_exporter -repo /data/repo -deploys /data/deploy.jsonl -listen :9101 >/dev/null
docker run -d --name luban591-prom --network "$NET" -p "127.0.0.1:${PROM_PORT}:9090" \
  -v "$ROOT/production/prometheus.yml":/etc/prometheus/prometheus.yml:ro \
  prom/prometheus:v2.55.1 \
  --config.file=/etc/prometheus/prometheus.yml --storage.tsdb.path=/prometheus \
  --storage.tsdb.retention.time=1h >/dev/null

for _ in $(seq 1 30); do
  curl -sf "http://127.0.0.1:${PROM_PORT}/-/ready" >/dev/null && break
  sleep 1
done
# 等第一次抓取真的成功（targets 里 health=up），否则下面的查询会拿到空结果
for _ in $(seq 1 30); do
  curl -s "http://127.0.0.1:${PROM_PORT}/api/v1/targets" | grep -q '"health":"up"' && break
  sleep 1
done

q() {
  curl -s --get "http://127.0.0.1:${PROM_PORT}/api/v1/query" --data-urlencode "query=$1" \
    | jq -r '.data.result[0].value[1] // "EMPTY"'
}

{
  echo "## 1) exporter 直出（curl /metrics）"
  curl -s "http://127.0.0.1:${EXP_PORT}/metrics" | grep -v '^#'
  echo
  echo "## 2) Prometheus 抓取状态（只有 job=dora 一条）"
  curl -s "http://127.0.0.1:${PROM_PORT}/api/v1/targets" \
    | jq -r '.data.activeTargets[] | "\(.labels.job) instance=\(.labels.instance) health=\(.health) lastError=\(.lastError)"'
  echo
  echo "## 3) PromQL 查五个数（原样回显，未四舍五入）"
  for m in dora_deployment_frequency_per_week dora_lead_time_median_hours \
           dora_lead_time_p85_hours dora_change_failure_rate_ratio \
           dora_failed_deployment_recovery_median_minutes dora_rework_rate_ratio; do
    echo "$m = $(q "$m")"
  done
  echo "dora_change_failure_rate_ratio * dora_deployment_frequency_per_week = $(q 'dora_change_failure_rate_ratio * dora_deployment_frequency_per_week')"
  echo "dora_lead_time_samples = $(q 'dora_lead_time_samples')"
  echo "dora_recovered_samples = $(q 'dora_recovered_samples')"
} | tee "$ROOT/production/raw/production-run.txt"