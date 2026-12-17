#!/bin/sh
# 在远程 Ubuntu 24.04 + Docker 上验证 56.5 生产版：
# prom/alertmanager:v0.27.0 + 事故编排器(bot) + alpine:3.20。
# 只创建/删除 luban565-* 容器与 luban565-net 网络，不碰同机其它容器。
set -u
BASE="$(cd "$(dirname "$0")" && pwd)"
RAW="$BASE/raw"
mkdir -p "$RAW" "$BASE/data" "$BASE/bin"
chmod 644 "$BASE"/*.yml 2>/dev/null || true
chmod 755 "$BASE/bin/bot" 2>/dev/null || true
AM_URL="http://127.0.0.1:19093"
BOT_URL="http://127.0.0.1:19095"

cleanup() {
  docker rm -f luban565-am luban565-bot >/dev/null 2>&1 || true
  docker network rm luban565-net >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

amtool() {
  docker run --rm --network host --entrypoint /bin/amtool \
    prom/alertmanager:v0.27.0 --alertmanager.url="$AM_URL" "$@"
}

post_alert() { # $1=service $2=alertname $3=severity $4=summary $5=action
  curl -s -o /dev/null -w "%{http_code}" -X POST "$AM_URL/api/v2/alerts" \
    -H 'Content-Type: application/json' \
    -d "[{\"labels\":{\"alertname\":\"$2\",\"service\":\"$1\",\"severity\":\"$3\"},\"annotations\":{\"summary\":\"$4\",\"action\":\"$5\"}}]"
  echo
}

wait_ready() { # $1=url $2=label
  i=0
  while [ $i -lt 30 ]; do
    if curl -sf "$1" >/dev/null 2>&1; then return 0; fi
    i=$((i + 1)); sleep 1
  done
  echo "timeout waiting $2"; return 1
}

{
  echo "== OS =="; grep -E '^(PRETTY_NAME|VERSION_ID)=' /etc/os-release; uname -r
  echo "== Docker =="; docker --version
  echo "== Alertmanager =="; docker run --rm --entrypoint /bin/alertmanager prom/alertmanager:v0.27.0 --version 2>&1
  echo "== amtool =="; docker run --rm --entrypoint /bin/amtool prom/alertmanager:v0.27.0 --version 2>&1
  echo "== alpine =="; docker run --rm alpine:3.20 cat /etc/alpine-release 2>&1
} > "$RAW/00-env.txt"

docker network create luban565-net >/dev/null

# 先复制一份可改的 active 配置（场景 B 会先放坏配置再恢复）
cp "$BASE/alertmanager.yml" "$BASE/active-alertmanager.yml"

docker run -d --name luban565-bot --network luban565-net --network-alias luban565-bot \
  -v "$BASE/data":/data -v "$BASE/bin":/bin-bot:ro -p 127.0.0.1:19095:8080 \
  alpine:3.20 /bin-bot/bot >/dev/null

docker run -d --name luban565-am --network luban565-net \
  -p 127.0.0.1:19093:9093 \
  -v "$BASE/active-alertmanager.yml":/etc/alertmanager/alertmanager.yml:ro \
  prom/alertmanager:v0.27.0 \
  --config.file=/etc/alertmanager/alertmanager.yml \
  --storage.path=/alertmanager --web.listen-address=:9093 \
  --cluster.listen-address= >/dev/null

wait_ready "$BOT_URL/healthz" bot
wait_ready "$AM_URL/-/ready" alertmanager

# ---------- 场景 A：正常分级 + 同服务 4 条告警分组 ----------
{
  echo "== A: amtool config routes test (good) =="
  docker run --rm --entrypoint /bin/amtool -v "$BASE/alertmanager.yml":/cfg.yml:ro \
    prom/alertmanager:v0.27.0 config routes test --config.file=/cfg.yml severity=critical
  echo "== A: 4 条 critical 告警（service=payment） =="
  post_alert payment PaySuccessLow critical "40% 用户支付失败（10:02 起）" "回滚 10:00 的发布"
  post_alert payment PayLatencyHigh critical "40% 用户支付失败（10:02 起）" "回滚 10:00 的发布"
  post_alert payment PayDBTimeout critical "40% 用户支付失败（10:02 起）" "回滚 10:00 的发布"
  post_alert payment PayQueueBacklog critical "40% 用户支付失败（10:02 起）" "回滚 10:00 的发布"
  sleep 6
  echo "== A: Alertmanager 收到的告警 =="
  curl -s "$AM_URL/api/v2/alerts" | tr ',' '\n' | grep -E 'alertname|service|state'
  echo "== A: bot 日志 =="
  docker logs luban565-bot 2>&1
  echo "== A: bot 状态页 =="
  curl -s "$BOT_URL/status"
  echo
} > "$RAW/01-normal.txt"

# ---------- 场景 B：路由拼写错配 → critical 落进 blackhole ----------
docker rm -f luban565-am >/dev/null 2>&1
cp "$BASE/alertmanager-bad.yml" "$BASE/active-alertmanager.yml"
docker run -d --name luban565-am --network luban565-net \
  -p 127.0.0.1:19093:9093 \
  -v "$BASE/active-alertmanager.yml":/etc/alertmanager/alertmanager.yml:ro \
  prom/alertmanager:v0.27.0 \
  --config.file=/etc/alertmanager/alertmanager.yml \
  --storage.path=/alertmanager --web.listen-address=:9093 \
  --cluster.listen-address= >/dev/null
wait_ready "$AM_URL/-/ready" alertmanager
{
  echo "== B: check-config (坏配置语法合法) =="
  docker run --rm --entrypoint /bin/amtool -v "$BASE/alertmanager-bad.yml":/cfg.yml:ro \
    prom/alertmanager:v0.27.0 check-config /cfg.yml 2>&1
  echo "rc=$?"
  echo "== B: routes test (坏配置) =="
  docker run --rm --entrypoint /bin/amtool -v "$BASE/alertmanager-bad.yml":/cfg.yml:ro \
    prom/alertmanager:v0.27.0 config routes test --config.file=/cfg.yml severity=critical
  echo "== B: 发 critical 告警（service=order） =="
  post_alert order OrderCreateFail critical "下单成功率降到 92%" "回滚 10:00 的发布"
  sleep 5
  echo "== B: Alertmanager 里告警仍在 firing =="
  curl -s "$AM_URL/api/v2/alerts" | tr ',' '\n' | grep -E 'alertname|service|state'
  echo "== B: bot 状态页（应仍只有 payment 1 起事故） =="
  curl -s "$BOT_URL/status"
  echo

  echo "== B: 修复配置为 alertmanager.yml 并 HUP 重载 =="
  cp "$BASE/alertmanager.yml" "$BASE/active-alertmanager.yml"
  docker kill -s HUP luban565-am >/dev/null
  sleep 2
  echo "== B: routes test (修复后) =="
  docker run --rm --entrypoint /bin/amtool -v "$BASE/alertmanager.yml":/cfg.yml:ro \
    prom/alertmanager:v0.27.0 config routes test --config.file=/cfg.yml severity=critical
  echo "== B: 再发一条 critical 告警（service=order） =="
  post_alert order OrderQueryFail critical "订单查询失败率 15%" "切流到备用机房"
  sleep 5
  echo "== B: bot 日志（tail） =="
  docker logs luban565-bot 2>&1 | tail -8
  echo "== B: bot 状态页 =="
  curl -s "$BOT_URL/status"
  echo
} > "$RAW/02-bad-route.txt"

# ---------- 场景 C：接收方宕机 → Alertmanager 通知失败并保留告警 ----------
docker stop luban565-bot >/dev/null
{
  echo "== C: 停掉 bot 后发 critical 告警（service=inventory） =="
  post_alert inventory InventoryDBDown critical "库存服务不可用" "切流到备用可用区"
  sleep 12
  echo "== C: Alertmanager 日志中的通知失败 =="
  docker logs luban565-am 2>&1 | grep -E "Notify for alerts failed|connection refused|inventory" | tail -8
  echo "== C: Alertmanager 里告警仍在 firing =="
  curl -s "$AM_URL/api/v2/alerts" | tr ',' '\n' | grep -E 'alertname|service|state' | tail -8
  echo "== C: bot 此时不可达 =="
  curl -s -o /dev/null -w "curl_rc=%{http_code}\n" "$BOT_URL/status" || echo "curl 连接失败"
  echo "== C: 重启 bot，等 Alertmanager 重试 =="
  docker start luban565-bot >/dev/null
  i=0
  while [ $i -lt 45 ]; do
    if docker logs luban565-bot 2>&1 | grep -q "service=inventory"; then break; fi
    i=$((i + 1)); sleep 1
  done
  echo "重试等待秒数=$i"
  echo "== C: bot 日志（inventory 相关） =="
  docker logs luban565-bot 2>&1 | grep -E "inventory|INC-" | tail -8
  echo "== C: bot 状态页 =="
  curl -s "$BOT_URL/status"
  echo
} > "$RAW/03-receiver-down.txt"

# ---------- 场景 D：静默（可退）→ 过期后恢复 ----------
{
  echo "== D: 加静默（service=cart，2 分钟） =="
  SID_OUT="$(amtool silence add alertname=PaySuccessLow service=cart --duration=2m --comment="发布窗口静默" 2>&1)"
  echo "$SID_OUT"
  SID="$(printf '%s\n' "$SID_OUT" | awk '{print $1}')"
  echo "SID=$SID"
  echo "== D: 静默期间发 critical 告警（service=cart） =="
  post_alert cart PaySuccessLow critical "购物车结算失败 20%" "回滚 10:00 的发布"
  sleep 5
  echo "== D: 被静默的告警 =="
  curl -s "$AM_URL/api/v2/alerts?silenced=true" | tr ',' '\n' | grep -E 'alertname|service|state|silenced' | tail -8
  echo "== D: bot 日志（应无 cart） =="
  docker logs luban565-bot 2>&1 | grep -c "service=cart" || true
  echo "== D: 静默列表 =="
  amtool silence query 2>&1
  echo "== D: 让静默过期 =="
  amtool silence expire "$SID" 2>&1
  sleep 11
  echo "== D: 过期后再发一条 critical 告警（service=cart） =="
  post_alert cart CartCheckoutSlow critical "购物车接口 P99 超 5 秒" "回滚 10:00 的发布"
  sleep 12
  echo "== D: bot 日志（cart 相关） =="
  docker logs luban565-bot 2>&1 | grep -E "cart|INC-" | tail -8
  echo "== D: bot 状态页 =="
  curl -s "$BOT_URL/status"
  echo
} > "$RAW/04-silence-rollback.txt"

{
  echo "== 最终 bot 日志 =="
  docker logs luban565-bot 2>&1
  echo "== 最终 Alertmanager 关键日志 =="
  docker logs luban565-am 2>&1 | grep -E "Notify for alerts failed|connection refused|BAD|reload" | tail -20
} > "$RAW/05-final-logs.txt"
echo "DONE"