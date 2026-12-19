#!/usr/bin/env bash
# 70.1 生产版全链路验收：在宿主机执行，通过 docker exec 驱动三个容器。
# 需要 luban701-mysql（mysql:8）、luban701-redis（redis:8.10.2）、luban701-app（golang:1.27.1-bookworm）已启动。
set -uo pipefail

APP_CT="${APP_CT:-luban701-app}"
MYSQL_CT="${MYSQL_CT:-luban701-mysql}"
REDIS_CT="${REDIS_CT:-luban701-redis}"
SECRET="${AUDIT_SECRET:-demo-audit-secret}"
BASE="http://127.0.0.1:8080"

api() { docker exec "$APP_CT" curl -sS "$@"; echo; }
mysqlq() { docker exec "$MYSQL_CT" mysql -uroot -N -B ch70_1 -e "$1"; }
redisq() { docker exec "$REDIS_CT" redis-cli "$@"; }
sig() { docker exec "$APP_CT" /work/bin/sign "$@"; }
getnum() { echo "$1" | sed -n "s/.*\"$2\":\([0-9]*\).*/\1/p" | head -1; }
getstr() { echo "$1" | sed -n "s/.*\"$2\":\"\([^\"]*\)\".*/\1/p" | head -1; }
cb_post() {
  local body
  body=$(printf '{"audit_id":"%s","content_id":%s,"result":"%s","ts":%s,"sig":"%s"}' "$1" "$2" "$3" "$4" "$5")
  api -X POST -H 'Content-Type: application/json' -d "$body" "$BASE/callback"
}
state() { mysqlq "SELECT CONCAT(status,'/',visibility,' v',version) FROM content_state WHERE content_id=$1;"; }

echo "===== 环境 ====="
echo -n "MySQL:   "; docker exec "$MYSQL_CT" mysql -uroot -N -e "SELECT VERSION();"
echo -n "Redis:   "; docker exec "$REDIS_CT" redis-cli info server | grep -oE "redis_version:.*" | tr -d '\r'
echo -n "Go:      "; docker exec "$APP_CT" go version
echo -n "schema:  "; mysqlq "SHOW TABLES;" | tr '\n' ' '; echo

echo
echo "===== 1. 正常发布：事务写 content + outbox，机审 pass，回调 applied ====="
R1=$(api -X POST "$BASE/content?author_id=42")
echo "POST /content -> $R1"
ID1=$(getnum "$R1" content_id)
AUDIT1=$(getstr "$R1" audit_id)
mysqlq "SELECT CONCAT('content_state: ',content_id,' ',status,'/',visibility,' v',version) FROM content_state WHERE content_id=${ID1};"
mysqlq "SELECT CONCAT('content_outbox: ',content_id,' ',topic,' ',status) FROM content_outbox WHERE content_id=${ID1};"
echo -n "GET /content/${ID1}?viewer=public -> "; api "$BASE/content/${ID1}?viewer=public"

echo
echo "===== 2. 失败路径 A：回调重复（Redis 短窗口 + MySQL 唯一键两层） ====="
TS=$(date +%s)
SIG1=$(sig "${AUDIT1}" "${ID1}" machine_pass "$TS" "$SECRET")
echo -n "同 audit_id 重投（Redis 挡） -> "; cb_post "${AUDIT1}" "${ID1}" machine_pass "$TS" "$SIG1"
redisq DEL "audit:dedup:${AUDIT1}" >/dev/null
echo -n "删掉 Redis 键再重投（MySQL 唯一键挡） -> "; cb_post "${AUDIT1}" "${ID1}" machine_pass "$TS" "$SIG1"
echo -n "状态未变 -> "; state "${ID1}"

echo
echo "===== 3. 失败路径 B：伪造签名 / 时间戳越界 ====="
echo -n "伪造签名 -> "; cb_post "fake-1" "${ID1}" post_review_reject "$TS" "deadbeef-forged-signature"
echo -n "时间戳越界 -> "; SIGOLD=$(sig "old-1" "${ID1}" post_review_reject 1 "$SECRET"); cb_post "old-1" "${ID1}" post_review_reject 1 "$SIGOLD"
echo -n "状态未变 -> "; state "${ID1}"

echo
echo "===== 4. 乱序旧回调：复审驳回先到，另一路旧 machine_pass 迟到 ====="
SIGR=$(sig "review-${ID1}" "${ID1}" post_review_reject "$TS" "$SECRET")
echo -n "post_review_reject -> "; cb_post "review-${ID1}" "${ID1}" post_review_reject "$TS" "$SIGR"
echo -n "旧 machine_pass（新 audit_id） -> "; SIGL=$(sig "late-${ID1}" "${ID1}" machine_pass "$TS" "$SECRET"); cb_post "late-${ID1}" "${ID1}" machine_pass "$TS" "$SIGL"
echo -n "终态 -> "; state "${ID1}"

echo
echo "===== 5. 失败路径 C：机审 500 / 超时 -> 保守转人审，再走 human_pass ====="
R500=$(api -X POST "$BASE/content?author_id=42&fault=500")
echo "fault=500 -> $R500"
ID500=$(getnum "$R500" content_id)
RTO=$(api -X POST "$BASE/content?author_id=42&fault=timeout")
echo "fault=timeout -> $RTO"
IDTO=$(getnum "$RTO" content_id)
echo -n "人审通过（${ID500}） -> "; TSH=$(date +%s); SIGHP=$(sig "human-${ID500}" "${ID500}" human_pass "$TSH" "$SECRET"); cb_post "human-${ID500}" "${ID500}" human_pass "$TSH" "$SIGHP"
echo -n "人审后状态 -> "; state "${ID500}"
echo -n "私密态出流校验（${IDTO}）：public="; api "$BASE/content/${IDTO}?viewer=public"
echo -n "私密态出流校验（${IDTO}）：author="; api "$BASE/content/${IDTO}?viewer=author"

echo
echo "===== 6. 可退开关：safe 时通过也先转人审，切回 normal 恢复 ====="
echo -n "切 safe -> "; api -X POST "$BASE/admin/switch?mode=safe"
RSAFE=$(api -X POST "$BASE/content?author_id=42")
echo "safe 下发布 -> $RSAFE"
echo -n "切 normal -> "; api -X POST "$BASE/admin/switch?mode=normal"
RNORM=$(api -X POST "$BASE/content?author_id=42")
echo "normal 下发布 -> $RNORM"

echo
echo "===== 7. 失败路径 D：Redis 停掉，回退 MySQL 唯一键继续工作 ====="
docker pause "$REDIS_CT" >/dev/null
RDR=$(api -X POST "$BASE/content?author_id=42")
echo "Redis 停后发布 -> $RDR"
IDDR=$(getnum "$RDR" content_id)
AUDDR=$(getstr "$RDR" audit_id)
TS2=$(date +%s); SIGDR=$(sig "${AUDDR}" "${IDDR}" machine_pass "$TS2" "$SECRET")
echo -n "Redis 停后同 audit_id 重投 -> "; cb_post "${AUDDR}" "${IDDR}" machine_pass "$TS2" "$SIGDR"
echo -n "状态 -> "; state "${IDDR}"
docker unpause "$REDIS_CT" >/dev/null
sleep 1
echo -n "Redis 恢复 -> "; redisq PING

echo
echo "===== 8. 开关越界参数校验 ====="
echo -n "mode=bad -> "; api -X POST "$BASE/admin/switch?mode=bad"

echo
echo "===== 9. DB 汇总 ====="
mysqlq "SELECT CONCAT('content_state rows=',COUNT(*)) FROM content_state;"
mysqlq "SELECT CONCAT('audit_callback_dedup rows=',COUNT(*)) FROM audit_callback_dedup;"
mysqlq "SELECT CONCAT('outbox pending=',SUM(status='pending'),' sent=',SUM(status='sent')) FROM content_outbox;"
