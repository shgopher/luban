#!/bin/bash
# 67.8 退款与售后逆向流程 · 生产版验证：在 mysql:8.4.3 客户端容器里对 MySQL 8.4.3 逐条执行并打印真实回显。
set -euo pipefail

HOST="${MYSQL_HOST:-127.0.0.1}"
PORT="${MYSQL_PORT:-13313}"
USER="${MYSQL_USER:-root}"
export MYSQL_PWD="${MYSQL_PWD:-refund678}"
DB=refund_db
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

echo "================ 0. 建库建表与订单/退货单 ================"
"${MYSQL[@]}" -e "DROP DATABASE IF EXISTS $DB; CREATE DATABASE $DB CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;"
"${MYSQL[@]}" "$DB" < schema.sql
sql "INSERT INTO pay_order(order_no,paid) VALUES
  ('O-9001',30000),('O-9002',10000),('O-9003',5000),('O-9004',10000);"
sql "INSERT INTO return_order(return_id,order_no,status) VALUES
  ('RT1','O-9001','RECEIVED'),('RT2','O-9003','WAITING');"

echo "================ 1. 部分/多次退款：正常、幂等、超时查单、失败重试 ================"
sql "CALL sp_apply_refund('R1','K1','O-9001',12000,'RT1',0);"
sql "CALL sp_refund_event('R1','SUCCESS');"
sql "CALL sp_apply_refund('R2','K1','O-9001',12000,'RT1',0);"
sql "CALL sp_apply_refund('R3','K3','O-9001',10000,'',0);"
sql "CALL sp_refund_event('R3','TIMEOUT');"
sql "CALL sp_refund_event('R3','QUERY_OK');"
sql "CALL sp_apply_refund('R4','K4','O-9001',8000,'',0);"
sql "CALL sp_refund_event('R4','FAIL');"
sql "CALL sp_refund_event('R4','RETRY_OK');"
sql "SELECT refund_no, order_no, amount, status, attempt_no, return_id FROM refund_order ORDER BY refund_no;"
sql "SELECT refund_no, attempt_no, outcome FROM refund_attempt ORDER BY refund_no, attempt_no;"

echo "================ 2. 失败路径 1：已退满再退（超退）================"
expect_fail "CALL sp_apply_refund('R5','K5','O-9001',100,'',0);  -- O-9001 已退 30000/30000" \
  "${MYSQL[@]}" "$DB" -e "CALL sp_apply_refund('R5','K5','O-9001',100,'',0);"

echo "================ 3. 全额退款只退剩余；失败路径 2：退货单未收货 ================"
sql "CALL sp_apply_refund('R6','K6','O-9002',4000,'',0);"
sql "CALL sp_refund_event('R6','SUCCESS');"
sql "CALL sp_apply_refund('R7','K7','O-9002',0,'',1);"
sql "CALL sp_refund_event('R7','SUCCESS');"
expect_fail "CALL sp_apply_refund('R8','K8','O-9003',5000,'RT2',0);  -- RT2 还是 WAITING" \
  "${MYSQL[@]}" "$DB" -e "CALL sp_apply_refund('R8','K8','O-9003',5000,'RT2',0);"

echo "================ 4. 可退：超时不乱退，先查单再决定释放还是入账 ================"
sql "CALL sp_apply_refund('R9','K9','O-9004',8000,'',0);"
sql "CALL sp_refund_event('R9','TIMEOUT');"
expect_fail "CALL sp_apply_refund('R10','K10','O-9004',3000,'',0);  -- 在途 8000，剩余可退 2000" \
  "${MYSQL[@]}" "$DB" -e "CALL sp_apply_refund('R10','K10','O-9004',3000,'',0);"
sql "CALL sp_refund_event('R9','QUERY_FAIL');"
sql "CALL sp_apply_refund('R10','K10','O-9004',3000,'',0);"
sql "CALL sp_refund_event('R10','SUCCESS');"

echo "================ 5. 重复成功回调：只入账一次 ================"
sql "CALL sp_refund_event('R1','SUCCESS');"

echo "================ 6. 汇总核对 ================"
sql "SELECT order_no, paid, refunded, paid-refunded AS remain FROM pay_order ORDER BY order_no;"
sql "SELECT COUNT(*) AS success_cnt, SUM(amount) AS refund_sum FROM refund_order WHERE status='SUCCESS';"
sql "SELECT COUNT(*) AS voucher_cnt, SUM(amount) AS voucher_sum FROM refund_voucher;"
sql "SELECT (SELECT SUM(paid) FROM pay_order) AS collected,
            (SELECT SUM(refunded) FROM pay_order) AS refunded,
            (SELECT SUM(paid) FROM pay_order) - (SELECT SUM(refunded) FROM pay_order) AS net_left;"
sql "SELECT status, COUNT(*) AS cnt FROM refund_order GROUP BY status ORDER BY status;"
echo "ALL CHECKS PASSED"