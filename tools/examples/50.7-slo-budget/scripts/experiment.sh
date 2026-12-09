#!/usr/bin/env bash
# 50.7 SLO 与错误预算：一次真实的多窗口燃烧率演练。
#
# 时间线（分钟：秒）：
#   T+0:00  启动 Prometheus 3.5.0 + 结算服务（0.2% 背景错误）+ 200 rps 压测
#   T+2:00  注入 100% 错误（模拟一次全挂）
#   T+6:00  恢复 0.2% 错误
#   T+13:00 结束，输出全程的 ratio1h / ratio5m / 告警状态
#
# 结果落在 .cache/experiment.log，正文引用的每一行都能在这里找到。
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p .cache

export GOFLAGS=-mod=mod
export GOCACHE="$PWD/.cache/gocache"      # 不写系统缓存目录，避免沙箱/权限问题
export GOMODCACHE="$PWD/.cache/gomodcache"
go build -o .cache/service ./service
go build -o .cache/loadgen ./loadgen

cleanup() {
  kill $(jobs -p) 2>/dev/null || true
  docker rm -f slo57-prom >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

docker rm -f slo57-prom >/dev/null 2>&1 || true
docker run -d --name slo57-prom -p 19090:9090 \
  -v "$PWD/prometheus/prometheus.yml":/etc/prometheus/prometheus.yml:ro \
  -v "$PWD/prometheus/rules-recording.yml":/etc/prometheus/rules-recording.yml:ro \
  -v "$PWD/prometheus/rules-burn.yml":/etc/prometheus/rules-burn.yml:ro \
  prom/prometheus:v3.5.0 \
  --config.file=/etc/prometheus/prometheus.yml \
  --storage.tsdb.retention.time=1d >/dev/null

./.cache/service -addr :9200 -instance checkout-1 -err 0.002 >.cache/service.log 2>&1 &
sleep 1
./.cache/loadgen -base http://127.0.0.1:9200 -rps 200 -dur 15m >.cache/loadgen.log 2>&1 &

for _ in $(seq 1 60); do
  curl -fsS http://127.0.0.1:19090/-/ready >/dev/null 2>&1 && break
  sleep 1
done
echo "prometheus ready at $(date +%H:%M:%S)"

sample() {
  local tag="$1"
  local ratio1h ratio5m state
  ratio1h=$(curl -fsS --get http://127.0.0.1:19090/api/v1/query \
    --data-urlencode 'query=route:http_errors:ratio1h{route="/checkout"}' |
    python3 -c 'import sys,json;r=json.load(sys.stdin)["data"]["result"];print(r[0]["value"][1] if r else "n/a")')
  ratio5m=$(curl -fsS --get http://127.0.0.1:19090/api/v1/query \
    --data-urlencode 'query=route:http_errors:ratio5m{route="/checkout"}' |
    python3 -c 'import sys,json;r=json.load(sys.stdin)["data"]["result"];print(r[0]["value"][1] if r else "n/a")')
  state=$(curl -fsS --get http://127.0.0.1:19090/api/v1/query \
    --data-urlencode 'query=ALERTS{alertname="CheckoutErrorBudgetBurnFast"}' |
    python3 -c 'import sys,json;r=json.load(sys.stdin)["data"]["result"];print(r[0]["metric"].get("alertstate","none") if r else "inactive")')
  printf '%s %-24s ratio1h=%s ratio5m=%s alert=%s\n' "$(date +%H:%M:%S)" "$tag" "$ratio1h" "$ratio5m" "$state" | tee -a .cache/experiment.log
}

echo "== T+0:00 基线（0.2% 背景错误，200 rps）" | tee -a .cache/experiment.log
for i in 1 2 3 4; do sample "baseline"; sleep 30; done

echo "== T+2:00 注入 100% 错误" | tee -a .cache/experiment.log
curl -fsS "http://127.0.0.1:9200/admin/err?rate=1.0" | tee -a .cache/experiment.log
for i in $(seq 1 8); do sleep 30; sample "burn"; done

echo "== T+6:00 恢复 0.2% 错误" | tee -a .cache/experiment.log
curl -fsS "http://127.0.0.1:9200/admin/err?rate=0.002" | tee -a .cache/experiment.log
for i in $(seq 1 14); do sleep 30; sample "recover"; done

echo "== 结束时三档告警的最终状态" | tee -a .cache/experiment.log
curl -fsS http://127.0.0.1:19090/api/v1/rules |
  python3 -c 'import sys,json;d=json.load(sys.stdin)["data"]["groups"];[print(g["name"], r["name"], r["state"], r["health"]) for g in d for r in g["rules"] if r["type"]=="alerting"]' |
  tee -a .cache/experiment.log
