#!/usr/bin/env bash
# 59.2 生产版：把 176 条工单事件回填进 Prometheus，算 P85、吞吐、WIP 与预测周期。
# 依赖：Docker、curl、python3；镜像 prom/prometheus:v2.55.1 与 golang:1.27.1-bookworm。
set -euo pipefail
cd "$(dirname "$0")"
IMAGE="${IMAGE:-prom/prometheus:v2.55.1}"
GO_IMAGE="${GO_IMAGE:-golang:1.27.1-bookworm}"
PORT="${PORT:-19092}"
NAME="luban592-prom-$$"
WORK="$(mktemp -d)"
chmod 755 "$WORK"
mkdir -p "$WORK/tsdb"
chmod 777 "$WORK/tsdb"
cleanup() { docker rm -f "$NAME" >/dev/null 2>&1 || true; rm -rf "$WORK"; }
trap cleanup EXIT

echo "== 1. 原理版：Go 模拟 12 周工单流 =="
docker run --rm -v "$PWD/../principle":/src -w /src -e GO111MODULE=off "$GO_IMAGE" go run main.go

echo "== 2. 回填：events.csv -> OpenMetrics =="
docker run --rm -v "$PWD":/src -w /src -e GO111MODULE=off "$GO_IMAGE" \
  go run ./backfill/main.go -events events.csv -end "$(( $(date +%s) - 60 ))" > "$WORK/om.txt"
echo "OpenMetrics 样本行数：$(grep -vc '^#' "$WORK/om.txt")"

echo "== 3. promtool 建 TSDB 块 =="
docker run --rm --entrypoint promtool -v "$WORK/om.txt":/om.txt:ro -v "$WORK/tsdb":/out \
  "$IMAGE" tsdb create-blocks-from openmetrics -q /om.txt /out

echo "== 4. promtool 检查规则与规则单测 =="
docker run --rm --entrypoint promtool -v "$PWD":/w -w /w "$IMAGE" check rules rules.yml
docker run --rm --entrypoint promtool -v "$PWD":/w -w /w "$IMAGE" test rules rules_test.yml

echo "== 5. 启动 Prometheus ($IMAGE) =="
docker run -d --name "$NAME" -p "127.0.0.1:$PORT:9090" \
  -v "$WORK/tsdb":/prometheus \
  -v "$PWD/prometheus.yml":/etc/prometheus/prometheus.yml:ro \
  -v "$PWD/rules.yml":/etc/prometheus/rules.yml:ro \
  "$IMAGE" --config.file=/etc/prometheus/prometheus.yml \
  --storage.tsdb.path=/prometheus --storage.tsdb.retention.time=120d --web.enable-lifecycle >/dev/null
for i in $(seq 1 30); do curl -sf "http://127.0.0.1:$PORT/-/ready" >/dev/null && break; sleep 1; done
sleep 16   # 等规则组完成第一次 15s 评估

q() {
  curl -s --get "http://127.0.0.1:$PORT/api/v1/query" --data-urlencode "query=$1" \
    | python3 -c 'import sys,json; r=json.load(sys.stdin)["data"]["result"]; print(r[0]["value"][1] if r else "EMPTY")'
}
qh() { q "$1" | python3 -c 'import sys; v=sys.stdin.read().strip(); print("EMPTY" if v=="EMPTY" else "%.2f" % (float(v)/3600))'; }

echo "== 6. PromQL 直接查询 =="
echo "P50(小时) = $(qh 'histogram_quantile(0.5, sum by (le) (increase(delivery_cycle_seconds_bucket[95d])))')"
echo "P85(小时) = $(qh 'histogram_quantile(0.85, sum by (le) (increase(delivery_cycle_seconds_bucket[95d])))')"
echo "P95(小时) = $(qh 'histogram_quantile(0.95, sum by (le) (increase(delivery_cycle_seconds_bucket[95d])))')"
echo "95 天内关闭件数 = $(q 'increase(delivery_cycle_seconds_count[95d])')"
echo "吞吐(件/周) = $(q 'increase(delivery_cycle_seconds_count[95d]) / 95 * 7')"
echo "时间加权 WIP L(件) = $(q 'increase(delivery_wip_seconds_total[95d]) / (95 * 86400)')"
echo "预测周期 W=L/λ(小时) = $(q '(increase(delivery_wip_seconds_total[95d]) / (95 * 86400)) / (increase(delivery_cycle_seconds_count[95d]) / 95) * 24')"

echo "== 7. 记录规则结果 =="
for m in effort:delivery_cycle_p85_seconds effort:delivery_throughput_per_week effort:delivery_wip_avg effort:delivery_cycle_predicted_hours; do
  echo "$m = $(q "$m")"
done

echo "== 8. 告警状态 =="
curl -s "http://127.0.0.1:$PORT/api/v1/alerts" | python3 -c '
import sys, json
for a in json.load(sys.stdin)["data"]["alerts"]:
    print(a["labels"].get("alertname"), a["state"], a["annotations"].get("summary"), "value=", a["value"])
'
