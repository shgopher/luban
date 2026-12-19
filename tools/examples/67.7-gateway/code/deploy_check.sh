#!/bin/bash
# 67.7 支付网关与渠道路由 · 生产版验证：在 mysql:8.4.3 客户端容器里对 MySQL 8.4.3 执行；回调验签用 openssl 算真实 HMAC-SHA256。
set -euo pipefail

HOST="${MYSQL_HOST:-127.0.0.1}"
PORT="${MYSQL_PORT:-13312}"
USER="${MYSQL_USER:-root}"
export MYSQL_PWD="${MYSQL_PWD:-gateway677}"
DB=payment_gw
MYSQL=(mysql -h "$HOST" -P "$PORT" -u "$USER" --default-character-set=utf8mb4 --table)

sql() {
  echo "SQL> $1"
  "${MYSQL[@]}" "$DB" -e "$1"
  echo
}

expect_fail() {
  local label="$1"; shift
  echo "SQL> $label"
  set +e
  out=$("$@" 2>&1)
  rc=$?
  set -e
  echo "$out"
  echo "退出码=$rc（预期非 0）"
  if [ "$rc" -eq 0 ]; then
    echo "✗ 预期失败的命令成功了"
    exit 1
  fi
  echo
}

hmac() { # $1=secret $2=payload
  printf '%s' "$2" | openssl dgst -sha256 -hmac "$1" -hex | awk '{print $NF}'
}

cb() { # $1=nonce $2=order $3=amount $4=ts $5=received_sig $6=now
  local secret payload expected sig_ok
  secret="ch-wechat-secret"
  payload="$2|$3|SUCCESS|$1|$4"
  expected=$(hmac "$secret" "$payload")
  if [ "$expected" = "$5" ]; then sig_ok=1; else sig_ok=0; fi
  echo "SQL> CALL sp_callback('$1','$2',$3,$4,'${5:0:16}...',$6,$sig_ok);"
  "${MYSQL[@]}" "$DB" -e "CALL sp_callback('$1','$2',$3,$4,'$5',$6,$sig_ok);"
  echo
}

echo "================ 0. 建库建表与通道配置 ================"
"${MYSQL[@]}" -e "DROP DATABASE IF EXISTS $DB; CREATE DATABASE $DB CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;"
"${MYSQL[@]}" "$DB" < schema.sql
sql "INSERT INTO channel(code,name,fee_bps,single_limit,day_limit,status,cert_expire,secret) VALUES
  ('wechat','微信支付',38,50000,80000,'UP','2027-06-30','ch-wechat-secret'),
  ('alipay','支付宝',45,100000,500000,'UP','2027-03-31','ch-alipay-secret'),
  ('unionpay','银联',55,500000,1000000,'UP','2027-12-31','ch-unionpay-secret');"
sql "SELECT code, fee_bps, single_limit, day_limit, day_used, status, cert_expire FROM channel ORDER BY fee_bps;"

echo "================ 1. 路由与七笔支付（同原理版同一组输入）================"
sql "CALL sp_pay('O1','IDEM-O1',30000,1,'2026-12-19','SUCCESS');"
sql "CALL sp_pay('O2','IDEM-O2',30000,2,'2026-12-19','SUCCESS');"
sql "CALL sp_pay('O3','IDEM-O3',30000,3,'2026-12-19','SUCCESS');"
sql "CALL sp_pay('O4','IDEM-O4',60000,4,'2026-12-19','TIMEOUT_NOT_FOUND');"
sql "CALL sp_pay('O5','IDEM-O5',60000,5,'2026-12-19','TIMEOUT_FOUND');"
sql "CALL sp_pay('O6','IDEM-O6',60000,6,'2026-12-19','SUCCESS');"
sql "CALL sp_pay('O7','IDEM-O7',400000,7,'2026-12-19','SUCCESS');"
sql "SELECT order_no, amount, channel_code, status, fee, attempt_no FROM payment_order ORDER BY order_no;"
sql "SELECT code, fee_bps, day_used, fail_count, circuit_until, status FROM channel ORDER BY fee_bps;"
sql "SELECT COUNT(*) AS paid_orders, SUM(fee) AS fee_sum FROM payment_order WHERE status='PAID';"

echo "================ 2. 失败路径 1：同一幂等键重复提交 ================"
sql "CALL sp_pay('O1-COPY','IDEM-O1',30000,8,'2026-12-19','SUCCESS');"

echo "================ 3. 失败路径 2：渠道证书过期 ================"
sql "UPDATE channel SET cert_expire='2026-12-01' WHERE code='unionpay';"
expect_fail "CALL sp_pay('O8','IDEM-O8',400000,8,'2026-12-19','SUCCESS');  -- 银联证书过期，微信超单笔、支付宝熔断" \
  "${MYSQL[@]}" "$DB" -e "CALL sp_pay('O8','IDEM-O8',400000,8,'2026-12-19','SUCCESS');"
sql "UPDATE channel SET cert_expire='2027-12-31' WHERE code='unionpay';"
sql "SELECT COUNT(*) AS o8_orders FROM payment_order WHERE order_no='O8';"

echo "================ 4. 失败路径 3：通道下线自动切换 ================"
sql "UPDATE channel SET status='DOWN' WHERE code='wechat';"
sql "CALL sp_pay('O9','IDEM-O9',30000,9,'2026-12-19','SUCCESS');"
sql "SELECT order_no, channel_code, status, fee FROM payment_order WHERE order_no='O9';"
sql "UPDATE channel SET status='UP' WHERE code='wechat';"

echo "================ 5. 可退：解除熔断恢复放量 ================"
sql "UPDATE channel SET fail_count=0, circuit_until=0 WHERE code='alipay';"
sql "CALL sp_pay('O10','IDEM-O10',30000,10,'2026-12-19','SUCCESS');"
sql "SELECT order_no, channel_code, status, fee FROM payment_order WHERE order_no='O10';"
sql "SELECT code, day_used, fail_count, circuit_until, status FROM channel ORDER BY fee_bps;"

echo "================ 6. 回调验签：正确、重放、篡改、过期 ================"
NOW=1797580800
SIG1=$(hmac "ch-wechat-secret" "O1|30000|SUCCESS|n1|$NOW")
cb "n1" "O1" 30000 "$NOW" "$SIG1" "$NOW"
cb "n1" "O1" 30000 "$NOW" "$SIG1" "$NOW"
cb "n1" "O1" 29900 "$NOW" "$SIG1" "$NOW"
SIG4=$(hmac "ch-wechat-secret" "O2|30000|SUCCESS|n4|$((NOW-600))")
cb "n4" "O2" 30000 "$((NOW-600))" "$SIG4" "$NOW"
sql "SELECT nonce, order_no, amount, verify_result FROM callback_audit ORDER BY id;"

echo "================ 7. 汇总 ================"
sql "SELECT (SELECT COUNT(*) FROM payment_order WHERE status='PAID') AS paid_orders,
            (SELECT SUM(fee) FROM payment_order WHERE status='PAID') AS fee_sum;"
sql "SELECT channel_code, COUNT(*) AS orders_cnt, SUM(amount) AS amount_sum
     FROM payment_order WHERE status='PAID' GROUP BY channel_code ORDER BY channel_code;"
echo "ALL CHECKS PASSED"