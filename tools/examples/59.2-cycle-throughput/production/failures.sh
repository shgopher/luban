#!/usr/bin/env bash
# 59.2 失败路径复现：粗桶、只统计 84 天内关闭、窗口错配、保留期太短。
set -euo pipefail
cd "$(dirname "$0")"
IMAGE="${IMAGE:-prom/prometheus:v2.55.1}"
GO_IMAGE="${GO_IMAGE:-golang:1.27.1-bookworm}"
PORT="${PORT:-19093}"
PORT2="${PORT2:-$((PORT+1))}"
NAME="luban592-fail-$$"
NAME2="luban592-ret-$$"
WORK="$(mktemp -d)"
chmod 755 "$WORK"; mkdir -p "$WORK/tsdb" "$WORK/tsdb-short"
chmod 777 "$WORK/tsdb" "$WORK/tsdb-short"
cleanup() { docker rm -f "$NAME" "$NAME2" >/dev/null 2>&1 || true; rm -rf "$WORK"; }
trap cleanup EXIT

docker run --rm -v "$PWD":/src -w /src -e GO111MODULE=off "$GO_IMAGE" \
  go run ./backfill/main.go -events events.csv -end "$(( $(date +%s) - 60 ))" > "$WORK/om.txt"
docker run --rm --entrypoint promtool -v "$WORK/om.txt":/om.txt:ro -v "$WORK/tsdb":/out \
  "$IMAGE" tsdb create-blocks-from openmetrics -q /om.txt /out
cp -R "$WORK/tsdb/." "$WORK/tsdb-short/"
chmod -R a+rwX "$WORK/tsdb" "$WORK/tsdb-short"

start_prom() { # $1=name $2=port $3=tsdb $4=retention
  docker run -d --name "$1" -p "127.0.0.1:$2:9090" \
    -v "$3":/prometheus \
    -v "$PWD/prometheus.yml":/etc/prometheus/prometheus.yml:ro \
    -v "$PWD/rules.yml":/etc/prometheus/rules.yml:ro \
    "$IMAGE" --config.file=/etc/prometheus/prometheus.yml \
    --storage.tsdb.path=/prometheus --storage.tsdb.retention.time="$4" >/dev/null
  for i in $(seq 1 30); do curl -sf "http://127.0.0.1:$2/-/ready" >/dev/null && break; sleep 1; done
  if [ "$(docker inspect -f '{{.State.Running}}' "$1" 2>/dev/null)" != "true" ]; then
    echo "容器 $1 未运行：" >&2; docker logs "$1" >&2 || true; exit 1
  fi
}
q() { curl -s --get "http://127.0.0.1:$PORT/api/v1/query" --data-urlencode "query=$1" \
  | python3 -c 'import sys,json; r=json.load(sys.stdin)["data"]["result"]; print(r[0]["value"][1] if r else "EMPTY")'; }
qh() { q "$1" | python3 -c 'import sys; v=sys.stdin.read().strip(); print("EMPTY" if v=="EMPTY" else "%.2f" % (float(v)/3600))'; }

start_prom "$NAME" "$PORT" "$WORK/tsdb" 120d
sleep 2

BASE=$(qh 'histogram_quantile(0.85, sum by (le) (increase(delivery_cycle_seconds_bucket[95d])))')
COARSE=$(qh 'histogram_quantile(0.85, sum by (le) (increase(delivery_cycle_coarse_seconds_bucket[95d])))')
CLOSED=$(qh 'histogram_quantile(0.85, sum by (le) (increase(delivery_cycle_closed_seconds_bucket[95d])))')
MISMATCH=$(q '(increase(delivery_wip_seconds_total[95d]) / (95 * 86400)) / (increase(delivery_cycle_seconds_count[95d]) / 84) * 24')
WRONG_TP=$(q 'increase(delivery_cycle_seconds_count[95d]) / 84 * 7')
PREDICTED=$(q '(increase(delivery_wip_seconds_total[95d]) / (95 * 86400)) / (increase(delivery_cycle_seconds_count[95d]) / 95) * 24')

python3 - "$BASE" "$COARSE" "$CLOSED" "$MISMATCH" "$WRONG_TP" "$PREDICTED" <<'PY'
import sys
base, coarse, closed, mismatch, tp, predicted = map(float, sys.argv[1:])
print(f"正确口径 P85                = {base:.2f} 小时")
print(f"失败 1 粗桶 P85             = {coarse:.2f} 小时（{coarse-base:+.2f} 小时，{100*(coarse-base)/base:+.1f}%）")
print(f"失败 2 只统计 84 天内关闭   = {closed:.2f} 小时（{closed-base:+.2f} 小时，{100*(closed-base)/base:+.1f}%）")
print(f"正确口径预测周期            = {predicted:.2f} 小时")
print(f"失败 3 窗口错配预测周期     = {mismatch:.2f} 小时（{mismatch-predicted:+.2f} 小时，{100*(mismatch-predicted)/predicted:+.1f}%）；错用 84 天吞吐 = {tp:.2f} 件/周")
PY

echo "-- 失败 1/2 的分子分母细节 --"
echo "粗桶 P50 = $(qh 'histogram_quantile(0.5, sum by (le) (increase(delivery_cycle_coarse_seconds_bucket[95d])))') 小时；粗桶 P95 = $(qh 'histogram_quantile(0.95, sum by (le) (increase(delivery_cycle_coarse_seconds_bucket[95d])))') 小时"
echo "closed 桶 P50 = $(qh 'histogram_quantile(0.5, sum by (le) (increase(delivery_cycle_closed_seconds_bucket[95d])))') 小时"
echo "normal 桶 P50 = $(qh 'histogram_quantile(0.5, sum by (le) (increase(delivery_cycle_seconds_bucket[95d])))') 小时"

echo "== 失败 4：保留期 15 天（默认值）会删掉 95 天历史块 =="
start_prom "$NAME2" "$PORT2" "$WORK/tsdb-short" 15d
sleep 3
DELETED=$(docker logs "$NAME2" 2>&1 | grep -c 'Deleting obsolete block' || true)
echo "启动日志里 'Deleting obsolete block' 行数 = $DELETED"
echo "保留 15 天后 95 天内关闭件数 = $(curl -s --get "http://127.0.0.1:$((PORT+1))/api/v1/query" --data-urlencode 'query=increase(delivery_cycle_seconds_count[95d])' | python3 -c 'import sys,json; r=json.load(sys.stdin)["data"]["result"]; print(r[0]["value"][1] if r else "EMPTY")')"
echo "保留 15 天后 P85(小时) = $(curl -s --get "http://127.0.0.1:$((PORT+1))/api/v1/query" --data-urlencode 'query=histogram_quantile(0.85, sum by (le) (increase(delivery_cycle_seconds_bucket[95d]))) / 3600' | python3 -c 'import sys,json; r=json.load(sys.stdin)["data"]["result"]; print("%.2f" % float(r[0]["value"][1]) if r else "EMPTY")')"
