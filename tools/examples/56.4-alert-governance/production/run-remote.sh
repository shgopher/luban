#!/usr/bin/env bash
# 56.4 告警治理 · 生产版验证脚本（Ubuntu 24.04 + Docker）
# 前置：镜像 prom/prometheus:v2.55.1、prom/alertmanager:v0.27.0、golang:1.24-alpine 已在本地；
#       $ROOT/bin/{backend,webhook,labelcheck} 已用 golang:1.24-alpine 编译好。
# 用法：bash run-remote.sh /tmp/luban564
# 只创建/清理 luban564-* 容器与 luban564-net，不碰别的容器。
set -u

ROOT="${1:-/tmp/luban564}"
cd "$ROOT" || exit 1
RAW="$ROOT/raw"
mkdir -p "$RAW"
NET=luban564-net
chmod -R a+rX "$ROOT/production"

cleanup() {
  docker rm -f luban564-backend luban564-webhook luban564-prom luban564-am >/dev/null 2>&1
  docker network rm "$NET" >/dev/null 2>&1
}
trap cleanup EXIT

list_alerts() {
  python3 - <<'PY'
import json, urllib.request
d = json.load(urllib.request.urlopen('http://127.0.0.1:28640/api/v1/alerts'))
alerts = d['data']['alerts']
if not alerts:
    print('(no active alerts)')
for a in sorted(alerts, key=lambda x: x['labels'].get('alertname', '')):
    l = a['labels']
    print(f"PROM_ALERT alertname={l.get('alertname')} state={a['state']} severity={l.get('severity')} team={l.get('team')}")
PY
}

# ---------- 0. 环境 ----------
{
  echo "== 00 环境 =="
  uname -srm
  grep PRETTY_NAME /etc/os-release
  docker --version
  docker image inspect prom/prometheus:v2.55.1 --format 'image={{.RepoTags}} id={{.Id}}' | cut -c1-72
  docker image inspect prom/alertmanager:v0.27.0 --format 'image={{.RepoTags}}'
  docker image inspect golang:1.24-alpine --format 'image={{.RepoTags}}'
  docker run --rm golang:1.24-alpine go version
} > "$RAW/00-env.txt" 2>&1

# ---------- 1. 静态检查（可抄） ----------
{
  echo "== promtool check rules =="
  docker run --rm --entrypoint /bin/promtool -v "$ROOT":/work -w /work/production \
    prom/prometheus:v2.55.1 check rules rules.yml 2>&1
  echo "RC=$?"
  echo
  echo "== promtool test rules =="
  docker run --rm --entrypoint /bin/promtool -v "$ROOT":/work -w /work/production \
    prom/prometheus:v2.55.1 test rules rules_test.yml 2>&1
  echo "RC=$?"
  echo
  echo "== amtool check-config =="
  docker run --rm --entrypoint /bin/amtool -v "$ROOT":/work -w /work/production \
    prom/alertmanager:v0.27.0 check-config alertmanager.yml 2>&1
  echo "RC=$?"
} > "$RAW/01-static-checks.txt" 2>&1

# ---------- 2. 失败路径（CI 拦门） ----------
{
  echo "== 失败路径 A：规则缺 team / runbook 标签，labelcheck 拦住 =="
  ./bin/labelcheck production/rules-bad.yml 2>&1
  echo "RC=$?"
  echo
  echo "== 失败路径 B：阈值被改坏（0.05 -> 0.50），promtool test rules 拦住 =="
  docker run --rm --entrypoint /bin/promtool -v "$ROOT":/work -w /work/production \
    prom/prometheus:v2.55.1 test rules rules_test_regressed.yml 2>&1
  echo "RC=$?"
  echo
  echo "== 失败路径 C：路由引用不存在的 receiver，amtool check-config 拦住 =="
  docker run --rm --entrypoint /bin/amtool -v "$ROOT":/work -w /work/production \
    prom/alertmanager:v0.27.0 check-config alertmanager-bad.yml 2>&1
  echo "RC=$?"
} > "$RAW/05-failure-paths.txt" 2>&1

# ---------- 3. 起链路（先不带抑制，看失败场景） ----------
docker rm -f luban564-backend luban564-webhook luban564-prom luban564-am >/dev/null 2>&1
docker network rm "$NET" >/dev/null 2>&1
docker network create "$NET" >/dev/null

docker run -d --name luban564-backend --network "$NET" \
  --entrypoint /work/bin/backend -v "$ROOT":/work:ro -p 127.0.0.1:28641:9100 \
  golang:1.24-alpine >/dev/null
docker run -d --name luban564-webhook --network "$NET" \
  --entrypoint /work/bin/webhook -v "$ROOT":/work:ro golang:1.24-alpine >/dev/null
docker run -d --name luban564-prom --network "$NET" \
  -v "$ROOT/production":/etc/prometheus:ro -p 127.0.0.1:28640:9090 \
  prom/prometheus:v2.55.1 \
  --config.file=/etc/prometheus/prometheus.yml --storage.tsdb.path=/tmp/prom \
  --web.enable-lifecycle >/dev/null
docker run -d --name luban564-am --network "$NET" \
  -v "$ROOT/production":/etc/am:ro -p 127.0.0.1:28643:9093 \
  prom/alertmanager:v0.27.0 \
  --config.file=/etc/am/alertmanager-noinhibit.yml --storage.path=/tmp/am \
  --cluster.listen-address= >/dev/null
sleep 8

{
  echo "== 健康态（1% 5xx）：不应有告警 =="
  list_alerts
  echo
  echo "== 调 /break（10% 5xx + CPU 92%）=="
  curl -s http://127.0.0.1:28641/break
  sleep 20
  echo "-- Prometheus 活跃告警 --"
  list_alerts
  echo "-- webhook 收到（alertmanager-noinhibit.yml，缺抑制）--"
  docker logs luban564-webhook 2>&1 | grep '^RECV' | sort
  echo "-- 通知条数（缺抑制）：$(docker logs luban564-webhook 2>&1 | grep -c '^RECV') --"
} > "$RAW/02-live-noinhibit.txt" 2>&1

# ---------- 4. 恢复健康，换带抑制的配置重跑 ----------
curl -s http://127.0.0.1:28641/fix >/dev/null
sleep 25
docker rm -f luban564-webhook >/dev/null 2>&1
docker rm -f luban564-am >/dev/null 2>&1
sleep 2
docker run -d --name luban564-webhook --network "$NET" \
  --entrypoint /work/bin/webhook -v "$ROOT":/work:ro golang:1.24-alpine >/dev/null
docker run -d --name luban564-am --network "$NET" \
  -v "$ROOT/production":/etc/am:ro -p 127.0.0.1:28643:9093 \
  prom/alertmanager:v0.27.0 \
  --config.file=/etc/am/alertmanager.yml --storage.path=/tmp/am \
  --cluster.listen-address= >/dev/null
sleep 5

{
  echo "== 调 /break 再次触发（alertmanager.yml，带抑制）=="
  curl -s http://127.0.0.1:28641/break
  sleep 20
  echo "-- Prometheus 活跃告警 --"
  list_alerts
  echo "-- Alertmanager 看到的告警（含抑制状态）--"
  docker run --rm --network "$NET" --entrypoint /bin/amtool prom/alertmanager:v0.27.0 \
    --alertmanager.url=http://luban564-am:9093 alert query 2>&1
  echo "-- 包含被抑制的告警（--inhibited）--"
  docker run --rm --network "$NET" --entrypoint /bin/amtool prom/alertmanager:v0.27.0 \
    --alertmanager.url=http://luban564-am:9093 alert query --inhibited 2>&1
  echo "-- webhook 收到（带抑制）--"
  docker logs luban564-webhook 2>&1 | grep '^RECV' | sort
  echo "-- 通知条数（带抑制）：$(docker logs luban564-webhook 2>&1 | grep -c '^RECV') --"
} > "$RAW/03-live-inhibit.txt" 2>&1

# ---------- 5. 可退：静默 + 规则回滚 ----------
{
  echo "== 可退 1：amtool silence add（2 分钟、带 author 与 comment）=="
  docker run --rm --network "$NET" --entrypoint /bin/amtool prom/alertmanager:v0.27.0 \
    --alertmanager.url=http://luban564-am:9093 silence add --duration=2m \
    --author=luban564 --comment="owner=checkout: 演练临时静默误报" \
    alertname=CheckoutHighErrorRate 2>&1
  echo "RC=$?"
  echo
  echo "== 静默列表 =="
  docker run --rm --network "$NET" --entrypoint /bin/amtool prom/alertmanager:v0.27.0 \
    --alertmanager.url=http://luban564-am:9093 silence query 2>&1
  echo
  echo "== 可退 2：规则改坏（阈值 0.5）-> reload -> 漏报 =="
  cp production/rules.yml /tmp/luban564-rules-good.yml
  cp production/rules-regressed.yml production/rules.yml
  curl -s -o /dev/null -w 'reload_http=%{http_code}\n' -X POST http://127.0.0.1:28640/-/reload
  sleep 12
  list_alerts
  echo
  echo "== 回滚规则（恢复 rules.yml）-> reload -> 告警回来 =="
  cp /tmp/luban564-rules-good.yml production/rules.yml
  curl -s -o /dev/null -w 'reload_http=%{http_code}\n' -X POST http://127.0.0.1:28640/-/reload
  sleep 12
  list_alerts
  echo
  echo "== 若规则文件有语法错，reload 会失败（非 200）且保留上一份好规则 =="
  cp production/rules.yml production/rules-broken.yml
  echo "groups: [ this is not valid" > production/rules-broken.yml
  cp production/rules-broken.yml production/rules.yml
  curl -s -o "$RAW/reload-bad-body.txt" -w 'reload_http=%{http_code}\n' -X POST http://127.0.0.1:28640/-/reload
  head -c 200 "$RAW/reload-bad-body.txt"; echo
  echo "-- 失败后活跃告警（旧规则仍生效，P1 还在）--"
  list_alerts
  cp /tmp/luban564-rules-good.yml production/rules.yml
  curl -s -o /dev/null -w 'reload_http=%{http_code}\n' -X POST http://127.0.0.1:28640/-/reload
  sleep 2
  rm -f production/rules-broken.yml
} > "$RAW/04-silence-and-reload.txt" 2>&1

# ---------- 6. 原始配置快照 ----------
cp production/rules.yml production/alertmanager.yml production/rules_test.yml "$RAW/" 2>/dev/null
echo "RAW written to $RAW"