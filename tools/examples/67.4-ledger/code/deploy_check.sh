#!/bin/bash
# 67.4 生产版验证：在 mysql:8.4.13 客户端容器里对远程 MySQL 8.4.13 逐条执行并打印真实回显。
set -euo pipefail

HOST="${MYSQL_HOST:-127.0.0.1}"
PORT="${MYSQL_PORT:-13308}"
USER="${MYSQL_USER:-root}"
export MYSQL_PWD="${MYSQL_PWD:-ledger}"
DB=ledger
MYSQL=(mysql -h "$HOST" -P "$PORT" -u "$USER" --default-character-set=utf8mb4 --table)

sql() {
  echo "SQL> $1"
  "${MYSQL[@]}" "$DB" -e "$1"
  echo
}

post_voucher() {
  local no="$1" biz="$2" summary="$3" json="$4"
  echo "SQL> CALL sp_post_voucher('$no','$biz','$summary', <2 条分录 JSON>);"
  "${MYSQL[@]}" "$DB" -e "CALL sp_post_voucher('$no','$biz','$summary', CAST('$json' AS JSON));"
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
sql "INSERT INTO account (account_no,name,kind,normal_side) VALUES
  ('A1001','渠道备付金','asset','D'),
  ('L2001','商户待结算','liability','C'),
  ('L2002','商户可提现','liability','C'),
  ('E5001','手续费支出','expense','D');"
sql "SELECT account_no, name, kind, normal_side, balance FROM account ORDER BY account_no;"

echo "================ 1. 正常入账 V1–V3（V3 是错记手续费）================"
post_voucher V1 PAY-001 '用户支付 1000 元' \
  '[{"account":"A1001","debit":100000,"credit":0},{"account":"L2001","debit":0,"credit":100000}]'
post_voucher V2 SETTLE-001 '结算 980 元给商户' \
  '[{"account":"L2001","debit":98000,"credit":0},{"account":"L2002","debit":0,"credit":98000}]'
post_voucher V3 FEE-WRONG '手续费错记成 200 元' \
  '[{"account":"E5001","debit":20000,"credit":0},{"account":"A1001","debit":0,"credit":20000}]'
echo "-- V3 之后的余额：手续费支出已经多了 180 元，但借贷仍然平衡 --"
sql "SELECT account_no, name, balance FROM account ORDER BY account_no;"

echo "================ 2. 冲正 V4 + 重记 V5 ================"
post_voucher V4 REV-V3 '冲正 V3：把 200 元反向记回' \
  '[{"account":"A1001","debit":20000,"credit":0},{"account":"E5001","debit":0,"credit":20000}]'
post_voucher V5 FEE-OK '重记正确手续费 20 元' \
  '[{"account":"E5001","debit":2000,"credit":0},{"account":"A1001","debit":0,"credit":2000}]'

echo "-- 每张凭证借贷核对 --"
sql "SELECT voucher_no, SUM(debit) AS debit, SUM(credit) AS credit, SUM(debit)-SUM(credit) AS diff
     FROM entry GROUP BY voucher_no ORDER BY voucher_no;"
echo "-- 日终试算平衡 --"
sql "SELECT SUM(debit) AS debit_total, SUM(credit) AS credit_total, SUM(debit)-SUM(credit) AS diff FROM entry;"
echo "-- 账户余额（派生表）--"
sql "SELECT account_no, name, normal_side, balance FROM account ORDER BY account_no;"
echo "-- 总分核对：余额表 vs 分录累加 --"
sql "SELECT a.account_no, a.balance,
       SUM(IF(a.normal_side='D', e.debit-e.credit, e.credit-e.debit)) AS derived,
       a.balance - SUM(IF(a.normal_side='D', e.debit-e.credit, e.credit-e.debit)) AS diff
     FROM account a JOIN entry e ON e.account_no=a.account_no
     GROUP BY a.account_no, a.balance, a.normal_side ORDER BY a.account_no;"
sql "SELECT (SELECT COUNT(*) FROM voucher) AS vouchers, (SELECT COUNT(*) FROM entry) AS entries;"

echo "================ 3. 失败路径 1：借贷不平整张回滚 ================"
expect_fail "CALL ... V6 借贷不平（借 100000 / 贷 99000）" \
  "${MYSQL[@]}" "$DB" -e "CALL sp_post_voucher('V6','PAY-002','错账：借贷不平', CAST('[{\"account\":\"A1001\",\"debit\":100000,\"credit\":0},{\"account\":\"L2001\",\"debit\":0,\"credit\":99000}]' AS JSON));"
sql "SELECT voucher_no, debit, credit FROM entry WHERE voucher_no='V6';
SELECT COUNT(*) AS vouchers, (SELECT COUNT(*) FROM entry) AS entries FROM voucher;"

echo "================ 4. 失败路径 2：改已记账分录被触发器拒绝 ================"
expect_fail "UPDATE entry SET debit=1999 WHERE voucher_no='V5' AND debit>0" \
  "${MYSQL[@]}" "$DB" -e "UPDATE entry SET debit=1999 WHERE voucher_no='V5' AND debit>0;"
sql "SELECT voucher_no, account_no, debit, credit FROM entry WHERE voucher_no='V5';"

echo "================ 5. 失败路径 3：同一个业务单号重复提交 ================"
expect_fail "CALL ... V1-RETRY 复用 biz_no=PAY-001" \
  "${MYSQL[@]}" "$DB" -e "CALL sp_post_voucher('V1-RETRY','PAY-001','重复提交', CAST('[{\"account\":\"A1001\",\"debit\":100000,\"credit\":0},{\"account\":\"L2001\",\"debit\":0,\"credit\":100000}]' AS JSON));"
sql "SELECT COUNT(*) AS vouchers, (SELECT COUNT(*) FROM entry) AS entries FROM voucher;"

echo "================ 6. 可退：备份恢复到新库核对 ================"
mysqldump -h "$HOST" -P "$PORT" -u "$USER" --single-transaction --routines --triggers "$DB" > /tmp/ledger_backup.sql
echo "mysqldump 备份字节数=$(wc -c < /tmp/ledger_backup.sql)"
"${MYSQL[@]}" -e "DROP DATABASE IF EXISTS ledger_restore; CREATE DATABASE ledger_restore CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;"
"${MYSQL[@]}" ledger_restore < /tmp/ledger_backup.sql
"${MYSQL[@]}" ledger_restore -e "SELECT SUM(debit) AS debit_total, SUM(credit) AS credit_total, SUM(debit)-SUM(credit) AS diff FROM entry;
SELECT account_no, balance FROM account ORDER BY account_no;"

echo "ALL CHECKS PASSED"