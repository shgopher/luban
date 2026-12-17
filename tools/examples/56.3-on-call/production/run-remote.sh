#!/bin/sh
# 56.3 生产版验证：远程 Ubuntu 24.04.1 + Docker 29.10.2
# 组件：prom/prometheus:v2.54.1 + prom/alertmanager:v0.27.0 + alpine:3.20（跑值班网关与订单指标替身）
# 只操作自建资源：luban563-* 容器、luban563-net 网络、$BASE 目录；退出时清理容器与网络。
# 时间压缩：值班网关 -step 5s，即 1 秒代表 1 分钟（线上 5 分钟时间盒）。
set -u
BASE=${BASE:-/root/luban563-20261217}
PROD=$BASE/production
RAW=$BASE/raw
BIN=$BASE/bin
mkdir -p "$RAW" "$BIN" "$PROD/active" "$PROD/active-am"

NET=luban563-net
PAGER_PORT=35630
AM_PORT=35631
PROM_PORT=35632
PAGER="http://127.0.0.1:$PAGER_PORT"
AM="http://127.0.0.1:$AM_PORT"
PROM="http://127.0.0.1:$PROM_PORT"
PROM_IMG=prom/prometheus:v2.54.1
AM_IMG=prom/alertmanager:v0.27.0
BASE_IMG=alpine:3.20

cleanup() {
  docker rm -f luban563-order luban563-pager luban563-prom luban563-alert >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
}
trap cleanup EXIT
cleanup
docker network create "$NET" >/dev/null

{
  date '+%F %T %Z'
  uname -a
  . /etc/os-release && echo "$PRETTY_NAME"
  docker version --format 'docker {{.Server.Version}}'
  go version
  docker run --rm "$AM_IMG" --version 2>&1 | head -1
  docker image inspect "$PROM_IMG" --format 'prometheus image {{.Id}}' | cut -c1-40
  docker image inspect "$AM_IMG" --format 'alertmanager image {{.Id}}' | cut -c1-40
  docker image inspect "$BASE_IMG" --format 'alpine image {{.Id}}' | cut -c1-40
} > "$RAW/00-env.txt" 2>&1

# ---------- 构建两个 Go 二进制 ----------
(cd "$PROD/order" && CGO_ENABLED=0 go build -o "$BIN/order" main.go) || exit 1
(cd "$PROD/pager" && CGO_ENABLED=0 go build -o "$BIN/pager" main.go) || exit 1

# ---------- 配置：演练用 alertmanager-drill.yml（多一个 drill 分组，每个场景一次新通知） ----------
cp "$PROD/alertmanager/alertmanager-drill.yml" "$PROD/active-am/alertmanager.yml"
cp "$PROD/prometheus/prometheus.yml" "$PROD/active/prometheus.yml"
cp "$PROD/prometheus/rules-drill.yml" "$PROD/active/rules.yml"
chmod -R a+rX "$PROD/active" "$PROD/active-am"

docker run -d --name luban563-order --network "$NET" --entrypoint /app \
  -v "$BIN/order:/app:ro" "$BASE_IMG" >/dev/null
docker run -d --name luban563-pager --network "$NET" --entrypoint /app \
  -p 127.0.0.1:$PAGER_PORT:9102 -v "$BIN/pager:/app:ro" "$BASE_IMG" -step 5s >/dev/null
docker run -d --name luban563-prom --network "$NET" --entrypoint /bin/prometheus \
  -p 127.0.0.1:$PROM_PORT:9090 -v "$PROD/active:/etc/prometheus:ro" "$PROM_IMG" \
  --config.file=/etc/prometheus/prometheus.yml --web.enable-lifecycle \
  --storage.tsdb.path=/prometheus >/dev/null
docker run -d --name luban563-alert --network "$NET" --entrypoint /bin/alertmanager \
  -p 127.0.0.1:$AM_PORT:9093 -v "$PROD/active-am:/etc/alertmanager" "$AM_IMG" \
  --config.file=/etc/alertmanager/alertmanager.yml \
  --storage.path=/alertmanager >/dev/null

i=0
until curl -fsS "$PROM/-/ready" >/dev/null 2>&1 && curl -fsS "$AM/-/ready" >/dev/null 2>&1 && curl -fsS "$PAGER/healthz" >/dev/null 2>&1; do
  i=$((i+1)); [ $i -gt 120 ] && { echo "服务启动超时"; exit 1; }; sleep 0.5
done

startline() { docker logs luban563-pager 2>&1 | wc -l | tr -d ' '; }
since() { docker logs luban563-pager 2>&1 | tail -n +$(($1 + 1)); }
wait_log() { # $1=起始行 $2=关键字 $3=最多等多少秒
  n=0
  while [ $n -lt $(( $3 * 5 )) ]; do
    if since "$1" | grep -q "$2"; then return 0; fi
    sleep 0.2; n=$((n+1))
  done
  return 1
}
reset_pager() { curl -s -X POST "$PAGER/reset" >/dev/null; sleep 0.2; }
set_drill() { # $1=场景字母：给规则加 drill 标签，强制产生一个新告警组
  sed "s/drill: .*/drill: $1/" "$PROD/prometheus/rules-drill.yml" > "$PROD/active/rules.yml"
  chmod a+r "$PROD/active/rules.yml"
  curl -s -o /dev/null -w "prometheus_reload_http=%{http_code}\n" -X POST "$PROM/-/reload"
}

# ---------- 0 启动后状态 ----------
{
  echo "### 0 启动后状态"
  echo "--- order 指标 ---"
  docker exec luban563-order wget -qO- http://127.0.0.1:9101/metrics
  echo "--- Prometheus 抓到的样本 ---"
  curl -s "$PROM/api/v1/query?query=order_error_ratio"
  echo
  echo "--- Prometheus 规则状态（节选）---"
  curl -s "$PROM/api/v1/rules" | grep -o '"state":"[a-z]*"\|"name":"OrderErrorRateHigh"\|"service":"order"' | head -6
  echo "--- alertmanager 健康 ---"
  curl -s -o /dev/null -w 'alertmanager_ready_http=%{http_code}\n' "$AM/-/ready"
} > "$RAW/01-prod-ready.txt" 2>&1

# ---------- A 正常路径：primary 很快 ack ----------
reset_pager
L=$(startline)
set_drill A >/dev/null
{
  echo "### A 正常路径：告警触发 → page primary → 很快 ack → 停止升级"
  wait_log "$L" "收到 firing" 90 || echo "等待 firing 超时"
  curl -s -X POST "$PAGER/ack" -H 'Content-Type: application/json' -d '{"who":"primary(order)"}' >/dev/null
  sleep 0.6
  echo "--- Alertmanager 里的 OrderErrorRateHigh（drill=A）---"
  docker exec luban563-alert amtool alert query drill=A --alertmanager.url=http://127.0.0.1:9093
  echo "--- 网关日志（本次新增）---"
  since "$L"
} > "$RAW/02-prod-normal.txt" 2>&1

# ---------- B 升级：primary 未接，secondary 在 manager 被叫之后才 ack ----------
reset_pager
L=$(startline)
set_drill B >/dev/null
{
  echo "### B 升级路径：primary 不接 → +5s secondary → +10s manager → +12s secondary ack"
  wait_log "$L" "收到 firing" 90 || echo "等待 firing 超时"
  sleep 12
  echo "--- 值班网关收到 ack ---"
  curl -s -X POST "$PAGER/ack" -H 'Content-Type: application/json' -d '{"who":"secondary(platform)"}'
  sleep 0.6
  echo "--- 网关日志（本次新增）---"
  since "$L"
} > "$RAW/03-prod-escalation.txt" 2>&1

# ---------- C 失败路径 1：路由标签写错 → 告警落进黑洞，没人被叫 ----------
reset_pager
cp "$PROD/prometheus/rules-misroute.yml" "$PROD/active/rules.yml"
chmod a+r "$PROD/active/rules.yml"
L=$(startline)
{
  echo "### C 失败路径 1：规则标签写成 service=payment，路由匹配不到 service=order"
  curl -s -o /dev/null -w 'prometheus_reload_http=%{http_code}\n' -X POST "$PROM/-/reload"
  n=0
  while [ $n -lt 300 ]; do
    if curl -s "$AM/api/v2/alerts" | grep -q '"drill":"C"'; then break; fi
    sleep 0.2; n=$((n+1))
  done
  echo "wait_alert_in_alertmanager_seconds=$((n / 5))"
  echo "--- Alertmanager 里的告警（drill=C 已在 firing，但路由到了默认 receiver：blackhole）---"
  docker exec luban563-alert amtool alert query drill=C --alertmanager.url=http://127.0.0.1:9093
  echo "--- 网关本次新增日志有没有 firing ---"
  since "$L" | grep -c "收到 firing" | sed 's/^/gateway_firing_count=/'
  since "$L"
} > "$RAW/04-prod-misroute.txt" 2>&1

# ---------- D 失败路径 2：没人 ack → 四层叫完进备用流程 ----------
reset_pager
L=$(startline)
set_drill D >/dev/null
{
  echo "### D 失败路径 2：告警没人 ack → +0/+5/+10/+15s 四层叫完 → +20s 仍未接，触发备用流程"
  wait_log "$L" "收到 firing" 90 || echo "等待 firing 超时"
  sleep 21.8
  echo "--- 网关日志（本次新增）---"
  since "$L"
} > "$RAW/05-prod-noack.txt" 2>&1

# ---------- E 可退：手动升级 / 静默 / 坏配置校验与回滚 ----------
reset_pager
L=$(startline)
set_drill E1 >/dev/null
{
  echo "### E1 手动升级：不等超时，立刻叫下一层"
  wait_log "$L" "收到 firing" 90 || echo "等待 firing 超时"
  sleep 0.4
  curl -s -X POST "$PAGER/escalate"
  sleep 0.4
  echo "--- 网关日志（本次新增）---"
  since "$L"
} > "$RAW/06a-prod-escalate-manual.txt" 2>&1

reset_pager
L=$(startline)
{
  echo "### E2 静默：告警风暴先压下去，到期自动恢复"
  SIL=$(docker exec luban563-alert amtool silence add alertname=OrderErrorRateHigh \
    --duration=20s --comment="drill: alert storm" --alertmanager.url=http://127.0.0.1:9093)
  echo "silence_id=$SIL"
  echo "--- silence query ---"
  docker exec luban563-alert amtool silence query --alertmanager.url=http://127.0.0.1:9093
  set_drill E2 >/dev/null
  sleep 9
  echo "--- 静默期间网关新增日志有没有 firing ---"
  since "$L" | grep -c "收到 firing" | sed 's/^/gateway_firing_count_while_silenced=/'
  echo "--- 手动解除静默 ---"
  docker exec luban563-alert amtool silence expire "$SIL" --alertmanager.url=http://127.0.0.1:9093
  docker exec luban563-alert amtool silence query --alertmanager.url=http://127.0.0.1:9093
} > "$RAW/06b-prod-silence.txt" 2>&1

reset_pager
{
  echo "### E3 坏配置校验失败 → 恢复上一份 → 重载成功"
  cp "$PROD/active-am/alertmanager.yml" "$PROD/active-am/alertmanager.yml.bak"
  cp "$PROD/alertmanager/alertmanager-bad.yml" "$PROD/active-am/alertmanager.yml"
  docker exec luban563-alert amtool check-config /etc/alertmanager/alertmanager.yml 2>&1
  echo "check_bad_rc=$?"
  cp "$PROD/active-am/alertmanager.yml.bak" "$PROD/active-am/alertmanager.yml"
  docker exec luban563-alert amtool check-config /etc/alertmanager/alertmanager.yml 2>&1
  echo "check_good_rc=$?"
  docker kill -s HUP luban563-alert >/dev/null 2>&1
  sleep 1.5
  curl -s -o /dev/null -w 'alertmanager_ready_http=%{http_code}\n' "$AM/-/ready"
  docker logs luban563-alert 2>&1 | tail -4
} > "$RAW/06c-prod-rollback.txt" 2>&1

docker logs luban563-pager > "$RAW/07-pager-full.log" 2>&1
curl -s "$PROM/api/v1/status/buildinfo" > "$RAW/08-prom-buildinfo.json" 2>&1
curl -s "$AM/api/v2/status" > "$RAW/09-am-status.json" 2>&1

echo "done: raw files in $RAW"
ls -1 "$RAW"