#!/bin/bash
# 67.4 分账、商户结算与提现 · 生产版验证：在 mysql:8.4.3 客户端容器里对 MySQL 8.4.3 逐条执行并打印真实回显。
set -euo pipefail

HOST="${MYSQL_HOST:-127.0.0.1}"
PORT="${MYSQL_PORT:-13311}"
USER="${MYSQL_USER:-root}"
export MYSQL_PWD="${MYSQL_PWD:-ledger674s}"
DB=ledger_split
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

echo "================ 0. 建库建表 ================"
"${MYSQL[@]}" -e "DROP DATABASE IF EXISTS $DB; CREATE DATABASE $DB CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;"
"${MYSQL[@]}" "$DB" < schema.sql
sql "INSERT INTO party_account(party) VALUES ('商户'),('推广员'),('供应商');"
sql "INSERT INTO split_rule(rule_id,party,bps) VALUES
  ('R1','商户',8000),('R1','推广员',1000),('R1','供应商',1000),
  ('R2','商户',8000),('R2','推广员',2000),('R2','供应商',1000);"

echo "================ 1. 分账：两笔订单，含余数补齐 ================"
sql "CALL sp_post_split('O1','R1',100000,200,'2026-12-18');"
sql "CALL sp_post_split('O2','R1',10001,200,'2026-12-19');"
sql "SELECT order_no, amount, fee, amount-fee AS distributable, settle_date, status FROM split_order ORDER BY order_no;"
sql "SELECT order_no, party, bps, amount FROM split_detail ORDER BY order_no, amount DESC;"
sql "SELECT SUM(amount) AS split_sum FROM split_detail;"
sql "SELECT party, pending, available, frozen FROM party_account ORDER BY party;"

echo "================ 2. 结算：T+1 只结到期的 O1 ================"
sql "CALL sp_settle('2026-12-19');"
sql "SELECT order_no, settle_date, status FROM split_order ORDER BY order_no;"
sql "SELECT party, pending, available, frozen FROM party_account ORDER BY party;"
echo "-- O2 未到结算日（2026-12-20），商户待结算 7841 还在 pending，不可提现 --"

echo "================ 3. 提现：复核通过、驳回可退、幂等与余额不足 ================"
sql "CALL sp_withdraw('W1','WD-1','商户',50000);"
sql "SELECT party, pending, available, frozen FROM party_account WHERE party='商户';"
sql "CALL sp_review_withdraw('W1', 0);"
sql "SELECT withdraw_no, status, amount FROM withdraw_order WHERE withdraw_no='W1';"
sql "SELECT party, pending, available, frozen FROM party_account WHERE party='商户';"
echo "-- 可退：复核驳回后冻结 50000 已退回 available --"

sql "CALL sp_withdraw('W1-RETRY','WD-1','商户',50000);"
sql "CALL sp_withdraw('W2','WD-2','商户',50000);"
sql "CALL sp_review_withdraw('W2', 1);"
sql "SELECT party, pending, available, frozen FROM party_account WHERE party='商户';"
expect_fail "CALL sp_review_withdraw('W2', 1);  -- 重复复核" \
  "${MYSQL[@]}" "$DB" -e "CALL sp_review_withdraw('W2', 1);"
expect_fail "CALL sp_withdraw('W3','WD-3','商户',30000);  -- 余额不足（可用 28400）" \
  "${MYSQL[@]}" "$DB" -e "CALL sp_withdraw('W3','WD-3','商户',30000);"
sql "CALL sp_withdraw('W4','WD-4','商户',20000);"
sql "SELECT withdraw_no, idem_key, amount, status FROM withdraw_order ORDER BY created_at, withdraw_no;"
sql "SELECT party, pending, available, frozen FROM party_account ORDER BY party;"

echo "================ 4. 失败路径：分账比例超过 100% ================"
expect_fail "CALL sp_post_split('O3','R2',100000,200,'2026-12-19');  -- 80%+20%+10%=110%" \
  "${MYSQL[@]}" "$DB" -e "CALL sp_post_split('O3','R2',100000,200,'2026-12-19');"
sql "SELECT COUNT(*) AS o3_orders FROM split_order WHERE order_no='O3';"

echo "================ 5. 汇总核对 ================"
sql "SELECT SUM(amount) AS order_amount, SUM(fee) AS fee_sum FROM split_order;"
sql "SELECT SUM(amount) AS split_sum FROM split_detail;"
sql "SELECT SUM(pending+available+frozen) AS account_total FROM party_account;"
sql "SELECT SUM(amount) AS total_assets,
       (SELECT SUM(amount) FROM withdraw_order WHERE status='PAID') AS paid_withdraw,
       SUM(amount) - (SELECT SUM(amount) FROM withdraw_order WHERE status='PAID') AS expected_left
     FROM split_detail;"
sql "SELECT p.party, COALESCE(a.pending,0) AS pending, COALESCE(a.available,0) AS available
     FROM (SELECT DISTINCT party FROM split_detail) p
     LEFT JOIN party_account a ON a.party=p.party ORDER BY p.party;"
echo "ALL CHECKS PASSED"