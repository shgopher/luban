#!/usr/bin/env bash
# 26.5 生产版一键演示：真实 MySQL 8.0.46 + GORM + 真 HTTP 服务 + CLI 两个入口。
# 前置：MySQL 已监听 ${DB_PORT:-56397}，root 密码 hex265_pwd；Go 1.21+；curl；mysql 客户端。
# 只写 luban265 库里的 orders / outbox 两张表，每次先 DROP 这两张表再造数；结束时再 DROP。
set -u
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/.." && pwd)"
OUT="${OUT:-$ROOT/raw/local.txt}"
DB_PORT="${DB_PORT:-56397}"
HTTP_PORT="${HTTP_PORT:-18065}"
DSN="root:hex265_pwd@tcp(127.0.0.1:${DB_PORT})/luban265?charset=utf8mb4&parseTime=True&loc=UTC"
: > "$OUT"

log() { printf '%s\n' "$*" | tee -a "$OUT"; }
mysqlx() { mysql -h127.0.0.1 -P"$DB_PORT" -uroot -phex265_pwd luban265 -e "$*" 2>/dev/null; }
http() {
  local method="$1" path="$2" body="${3-}" out code payload
  if [ -n "$body" ]; then
    out=$(curl --noproxy '*' -s -w '\n%{http_code}' -X "$method" \
      -H 'Content-Type: application/json' -d "$body" "http://127.0.0.1:${HTTP_PORT}${path}")
  else
    out=$(curl --noproxy '*' -s -w '\n%{http_code}' -X "$method" "http://127.0.0.1:${HTTP_PORT}${path}")
  fi
  payload=$(printf '%s\n' "$out" | head -1)
  code=$(printf '%s\n' "$out" | tail -1)
  printf 'HTTP=%s %s' "$code" "$payload"
}

log "== 0. 建库造数 =="
mysql -h127.0.0.1 -P"$DB_PORT" -uroot -phex265_pwd -e \
  "CREATE DATABASE IF NOT EXISTS luban265 CHARACTER SET utf8mb4;" 2>/dev/null
mysqlx "DROP TABLE IF EXISTS outbox; DROP TABLE IF EXISTS orders;
CREATE TABLE orders(id VARCHAR(32) PRIMARY KEY, status VARCHAR(16) NOT NULL, version INT NOT NULL DEFAULT 0);
CREATE TABLE outbox(id BIGINT AUTO_INCREMENT PRIMARY KEY, topic VARCHAR(64) NOT NULL, payload JSON NOT NULL);
INSERT INTO orders(id,status,version) VALUES ('O1','PAID',0),('O2','SHIPPED',0),('O3','CREATED',0);"
log "$(mysqlx 'SELECT * FROM orders ORDER BY id;')"

log "== 1. 启动 HTTP 服务 =="
cd "$ROOT"
go build -o /tmp/hex265-prod ./production || exit 1
/tmp/hex265-prod -dsn "$DSN" -addr ":${HTTP_PORT}" -mode serve > /tmp/hex265-server.log 2>&1 &
PID=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do
  grep -q SERVING /tmp/hex265-server.log 2>/dev/null && break
  sleep 0.2
done
log "server_log: $(grep SERVING /tmp/hex265-server.log)"

log "== 2. HTTP 入口（成功 / 业务规则 / 幂等） =="
for tc in 'O1|用户改主意' 'O2|下错单' 'O9|测试' 'O1|重复取消'; do
  id="${tc%%|*}"; reason="${tc#*|}"
  body=$(printf '{"reason":"%s"}' "$reason")
  log "POST /orders/${id}/cancel -> $(http POST "/orders/${id}/cancel" "$body")"
done

log "== 3. CLI 入口：同一核心，零改动 =="
/tmp/hex265-prod -dsn "$DSN" -mode cli -args 'O3 重复下单' | tee -a "$OUT"

log "== 4. 失败路径：空 DSN / 连不上的端口 / 空原因 / 方法不对 =="
msg=$(/tmp/hex265-prod -dsn '' -mode cli -args 'O1 测试' 2>&1); rc=$?
log "empty_dsn: ${msg} (rc=${rc})"
msg=$(/tmp/hex265-prod -dsn 'root:bad@tcp(127.0.0.1:1)/luban265' -mode cli -args 'O1 测试' 2>&1); rc=$?
log "bad_port:  $(printf '%s' "$msg" | head -1) (rc=${rc})"
log "empty_reason -> $(http POST '/orders/O3/cancel' '{"reason":""}')"
log "GET -> $(http GET '/orders/O1/cancel')"

log "== 5. 组装点：两个入口共用同一份 core =="
log "core 包被两个 main import，core.NewCancelOrder 的函数体两边逐字相同："
grep -n 'core.NewCancelOrder' "$ROOT/principle/main.go" "$ROOT/production/main.go" | tee -a "$OUT"

log "== 6. 验证落库结果（outbox 的 at 归一化，避免时间戳漂移） =="
log "$(mysqlx 'SELECT * FROM orders ORDER BY id;')"
log "$(mysqlx "SELECT topic, JSON_SET(payload, '$.at', 'TS') AS payload_norm FROM outbox ORDER BY id;")"

log "== 7. 可退：停服务、清表 =="
kill "$PID" 2>/dev/null
wait "$PID" 2>/dev/null
mysqlx "DROP TABLE IF EXISTS outbox; DROP TABLE IF EXISTS orders;"
log "已停本次启动的服务 PID=${PID}，已清本次创建的两张表；未删容器、镜像或其它数据。"
