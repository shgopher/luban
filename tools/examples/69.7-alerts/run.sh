#!/usr/bin/env bash
# 69.7 告警规则、去重抑制与处置闭环：全流程实跑脚本。
# 组成部分：Go 告警服务（指标 + webhook 接收 + ack/close 台账）、Prometheus（规则评估）、Alertmanager（分组 / 去重 / 抑制 / 静默）。
set -euo pipefail
cd "$(dirname "$0")"

RAW=raw
mkdir -p "$RAW"
NET=luban697-net
SVC=luban697-svc
PROM=luban697-prom
AM=luban697-am
TMP=$(mktemp -d /tmp/luban697-XXXXXX)
CFG="$TMP/cfg"
mkdir -p "$CFG"
cp config/*.yml "$CFG/"

cleanup() {
  docker rm -f $SVC $PROM $AM >/dev/null 2>&1 || true
  docker network rm $NET >/dev/null 2>&1 || true
  rm -rf "$TMP"
}
trap cleanup EXIT

say() { echo; echo "########## $* ##########"; }
py() { python3 inspect.py "$1"; }
wait_http() {
  local url=$1 n=0
  until curl -sf "$url" >/dev/null 2>&1; do
    n=$((n + 1))
    [ $n -gt 60 ] && echo "等待 $url 超时" && exit 1
    sleep 0.5
  done
}

{
  say "00 环境与构建"
  echo "host: $(uname -srm) / docker $(docker version --format '{{.Server.Version}}')"
  echo "--- prometheus ---"
  docker run --rm --entrypoint /bin/prometheus prom/prometheus:v2.55.1 --version 2>&1 | head -2
  echo "--- alertmanager ---"
  docker run --rm --entrypoint /bin/alertmanager prom/alertmanager:v0.27.0 --version 2>&1 | head -2
  echo "--- go build ---"
  docker run --rm -v "$PWD:/src" -w /src -v "$TMP:/out" golang:1.27.1-bookworm sh -c \
    'gofmt -l app principle; go vet ./app ./principle && go build -o /out/svc ./app && echo build-ok'
} >"$RAW/00-env.txt" 2>&1

{
  say "01 原理版（纯 Go 15 个时间片）"
  docker run --rm -v "$PWD:/src" -w /src golang:1.27.1-bookworm go run ./principle
} >"$RAW/01-principle.txt" 2>&1

{
  say "02 启动 Prometheus + Alertmanager + 告警服务"
  docker network create $NET >/dev/null
  docker run -d --name $SVC --network $NET -p 127.0.0.1:16971:16971 -p 127.0.0.1:16972:16972 \
    -v "$TMP/svc:/app/svc:ro" golang:1.27.1-bookworm /app/svc -metrics-port 16971 -webhook-port 16972 >/dev/null
  docker run -d --name $PROM --network $NET -p 127.0.0.1:19090:19090 \
    -v "$CFG:/etc/prometheus:ro" prom/prometheus:v2.55.1 \
    --config.file=/etc/prometheus/prometheus.yml --storage.tsdb.path=/prometheus --web.enable-lifecycle \
    --web.listen-address=:19090 >/dev/null
  docker run -d --name $AM --network $NET -p 127.0.0.1:19093:9093 \
    -v "$CFG:/etc/alertmanager" prom/alertmanager:v0.27.0 \
    --config.file=/etc/alertmanager/alertmanager.yml --storage.path=/alertmanager >/dev/null
  wait_http http://127.0.0.1:19090/-/ready
  wait_http http://127.0.0.1:19093/-/ready
  wait_http http://127.0.0.1:16971/metrics
  echo "--- 抓取目标健康状态 ---"
  for i in $(seq 1 20); do
    OUT=$(curl -s http://127.0.0.1:19090/api/v1/targets | python3 -c '
import json,sys
for t in json.load(sys.stdin)["data"]["activeTargets"]:
    print(" ", t["labels"]["job"], t["scrapeUrl"], "health=" + t["health"])' 2>/dev/null || true)
    [ -n "$OUT" ] && break
    sleep 0.5
  done
  echo "${OUT:-（无目标）}"

  say "03 A 正常态：无告警、无通知"
  sleep 3
  py prom; py am; py counts

  say "04 B 单设备超温：for=2s 后 firing，同指纹只通知一次"
  curl -s "http://127.0.0.1:16971/admin/mode?m=high"; echo
  sleep 7
  py prom; py am; py inc; py notif
  echo "--- 继续等 4 秒：仍在 firing，但 repeat_interval=1h，不应有新通知 ---"
  sleep 4
  py counts; py inc

  say "05 C 网关离线：抑制同网关设备告警通知"
  curl -s "http://127.0.0.1:16971/admin/mode?m=hot_gw_down"; echo
  sleep 6
  py prom; py am; py inc; py notif

  say "06 D 风暴：gw-03 四台设备同时超温，按组聚成一条通知"
  curl -s "http://127.0.0.1:16971/admin/mode?m=storm"; echo
  sleep 7
  py am; py inc; py notif

  say "07 E 恢复 + 确认 / 关闭闭环"
  curl -s "http://127.0.0.1:16971/admin/mode?m=normal"; echo
  sleep 7
  py am; py notif
  echo "--- 未确认就关闭 I-01（应 409）---"
  curl -s -o /dev/null -w "HTTP %{http_code}\n" "http://127.0.0.1:16972/close?id=I-01&note=未确认直接关"
  curl -s "http://127.0.0.1:16972/close?id=I-01&note=未确认直接关"; echo
  echo "--- 确认不存在的 I-99（应 404）---"
  curl -s -o /dev/null -w "HTTP %{http_code}\n" "http://127.0.0.1:16972/ack?id=I-99&by=老周"
  echo "--- 老周确认 I-01，再关闭并生成复盘 ---"
  curl -s "http://127.0.0.1:16972/ack?id=I-01&by=老周"; echo
  curl -s "http://127.0.0.1:16972/close?id=I-01&note=现场复测正常"
  echo
  py inc

  say "08 F 静默窗口：HighTemp 暂不通知，删除静默后补发"
  SID=$(curl -s -X POST http://127.0.0.1:19093/api/v2/silences -H 'Content-Type: application/json' -d "$(python3 - <<'EOF'
import json, datetime
now = datetime.datetime.now(datetime.timezone.utc)
start = now.strftime("%Y-%m-%dT%H:%M:%S.000Z")
end = (now + datetime.timedelta(minutes=10)).strftime("%Y-%m-%dT%H:%M:%S.000Z")
print(json.dumps({"matchers": [{"name": "alertname", "value": "HighTemp", "isRegex": False}], "startsAt": start, "endsAt": end, "createdBy": "老周", "comment": "计划维护窗口"}))
EOF
)" | python3 -c 'import json,sys; print(json.load(sys.stdin)["silenceID"])')
  echo "静默 ID: $SID"
  curl -s "http://127.0.0.1:16971/admin/mode?m=high"; echo
  sleep 6
  py am; py counts
  echo "--- 删除静默，等待补发 ---"
  curl -s -X DELETE "http://127.0.0.1:19093/api/v2/silence/$SID" >/dev/null || true
  sleep 6
  py am; py inc; py notif

  say "09 G 配置退回滚：去掉抑制规则后告警通知被放出，再恢复"
  curl -s "http://127.0.0.1:16971/admin/mode?m=normal" >/dev/null
  sleep 7
  echo "--- 先回到正常态，所有告警恢复 ---"
  py am; py counts
  docker exec $AM sh -c 'cp /etc/alertmanager/alertmanager.yml /etc/alertmanager/alertmanager.yml.bak && cp /etc/alertmanager/alertmanager-no-inhibit.yml /etc/alertmanager/alertmanager.yml'
  curl -s -X POST http://127.0.0.1:19093/-/reload
  echo "已 reload 去掉 inhibit_rules 的配置"
  curl -s "http://127.0.0.1:16971/admin/mode?m=hot_gw_down"; echo
  sleep 7
  py am; py notif; py counts
  docker exec $AM sh -c 'cp /etc/alertmanager/alertmanager.yml.bak /etc/alertmanager/alertmanager.yml'
  curl -s -X POST http://127.0.0.1:19093/-/reload
  echo "已恢复带抑制规则的配置并 reload"
  sleep 1
  py am; py counts
  curl -s "http://127.0.0.1:16971/admin/mode?m=normal"; echo
  sleep 6
  py am; py counts
} >"$RAW/02-prod.txt" 2>&1

{
  say "03 清理"
  docker rm -f $SVC $PROM $AM
  docker network rm $NET
  echo "剩余 luban697 容器: $(docker ps -a --filter 'name=luban697' --format '{{.Names}}' | wc -l | tr -d ' ')"
  echo "剩余 luban697 网络: $(docker network ls --filter 'name=luban697' --format '{{.Name}}' | wc -l | tr -d ' ')"
} >"$RAW/03-cleanup.txt" 2>&1
trap - EXIT
rm -rf "$TMP"

echo "完成，回显在 $PWD/raw/"