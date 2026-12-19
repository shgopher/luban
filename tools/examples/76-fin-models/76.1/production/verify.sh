#!/usr/bin/env bash
# 76.1 生产版验证：PostgreSQL 16.16 日终批量（总账过账 / 试算平衡 / 科目树 / 总分核对 / 断点续跑）
# 跑法：在 equipped Docker 的 Linux 机器上执行 bash verify.sh
set -euo pipefail
cd "$(dirname "$0")"

PG=luban761-pg
IMG=postgres:16-alpine
DAY=2026-12-18

cleanup() {
  docker rm -f -v "$PG" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker run -d --name "$PG" \
  -e POSTGRES_PASSWORD=ledger -e POSTGRES_DB=ledger -e TZ=Asia/Shanghai \
  "$IMG" >/dev/null

ready=0
for _ in $(seq 1 90); do
  if docker exec "$PG" psql -h 127.0.0.1 -U postgres -d ledger -Atc "SELECT 1" >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 2
done
if [ "$ready" != "1" ]; then
  echo "PostgreSQL 容器未在 180 秒内就绪"
  docker logs "$PG" 2>&1 | tail -20
  exit 1
fi

q() { docker exec -i "$PG" psql -h 127.0.0.1 -U postgres -d ledger -X -v ON_ERROR_STOP=1 "$@"; }

echo "== 0. 环境 =="
q -Atc "SELECT 'PostgreSQL ' || current_setting('server_version')"

echo
echo "== 1. 建表并写入 5 张凭证（与原理版同一组数据）=="
q -q -f - < schema.sql
q -q -f - < seed.sql
q -c "SELECT voucher_no, ROUND(SUM(debit)) AS debit, ROUND(SUM(credit)) AS credit
      FROM entry GROUP BY voucher_no ORDER BY voucher_no"

echo
echo "== 2. 期末余额表（与原理版同一组数字）=="
q -c "SELECT a.account_no, a.name, g.kind, a.balance
      FROM account a JOIN gl_account g ON g.code = a.gl_code
      ORDER BY a.account_no"

echo
echo "== 3. 科目树汇总（父 = 子之和）=="
q -c "SELECT code, name, rollup, children_sum, ok FROM v_tree ORDER BY code"

echo
echo "== 4. 试算平衡（期末余额口径）=="
q -c "SELECT debit_total, credit_total, diff FROM v_trial"

echo
echo "== 5. 失败路径 1：不平衡凭证 V006 被延迟约束拒绝 =="
set +e
out=$(q -c "SELECT post_voucher('V006','PAY-006',DATE '$DAY','故意不平衡',
  '[{\"acct\":\"ACC-1001\",\"dr\":500,\"cr\":0},{\"acct\":\"ACC-2001\",\"dr\":0,\"cr\":400}]'::jsonb)" 2>&1)
rc=$?
set -e
echo "$out"
echo "退出码=${rc}（预期非 0）"
q -c "SELECT (SELECT COUNT(*) FROM voucher) AS vouchers, (SELECT COUNT(*) FROM entry) AS entries,
             (SELECT balance FROM account WHERE account_no='ACC-2001') AS acc_2001"

echo
echo "== 6. 失败路径 2：同一业务单号 PAY-001 重复提交 =="
set +e
out=$(q -c "SELECT post_voucher('V001-RETRY','PAY-001',DATE '$DAY','重复提交',
  '[{\"acct\":\"ACC-1001\",\"dr\":1,\"cr\":0},{\"acct\":\"ACC-2001\",\"dr\":0,\"cr\":1}]'::jsonb)" 2>&1)
rc=$?
set -e
echo "$out"
echo "退出码=${rc}（预期非 0）"
q -c "SELECT (SELECT COUNT(*) FROM voucher) AS vouchers, (SELECT COUNT(*) FROM entry) AS entries"

echo
echo "== 7. 日终批量：在 2_trial 中断，重跑从检查点续跑（幂等）=="
set +e
out=$(docker exec -e PGOPTIONS='-c eod.fail_at=2_trial' -i "$PG" \
  psql -h 127.0.0.1 -U postgres -d ledger -X -v ON_ERROR_STOP=1 -c "CALL run_eod(DATE '$DAY')" 2>&1)
rc=$?
set -e
echo "$out"
echo "退出码=${rc}（预期非 0）"
echo "-- 中断后的检查点 --"
q -c "SELECT step, status FROM batch_checkpoint WHERE biz_date = DATE '$DAY' ORDER BY step"
q -c "SELECT COUNT(*) AS gl_daily_rows FROM gl_daily WHERE gl_date = DATE '$DAY'"

echo
echo "-- 重跑（跳过已完成步骤，继续剩余步骤）--"
q -c "CALL run_eod(DATE '$DAY')"
echo "-- 再跑一遍（全部跳过；总账不发生翻倍）--"
q -c "CALL run_eod(DATE '$DAY')"
q -c "SELECT COUNT(*) AS gl_daily_rows, SUM(debit_total) AS dr, SUM(credit_total) AS cr
      FROM gl_daily WHERE gl_date = DATE '$DAY'"
q -c "SELECT step, status FROM batch_checkpoint WHERE biz_date = DATE '$DAY' ORDER BY step"
q -c "SELECT biz_date, debit_total, credit_total, diff FROM eod_report"

echo
echo "== 8. 失败路径 3：偷偷改余额 100 元，总分核对报差额 =="
q -q -c "UPDATE account SET balance = balance + 100 WHERE account_no='ACC-2001'"
q -c "SELECT gl_code, gl_bal, detail_bal, diff FROM v_recon WHERE diff <> 0"
q -q -c "UPDATE account SET balance = balance - 100 WHERE account_no='ACC-2001'"

echo

echo
echo "== 9. 可退：冲正一张错账（不删不改原凭证） =="
q -c "SELECT account_no, balance FROM account
      WHERE account_no IN ('ACC-2001','ACC-4001') ORDER BY account_no"
q -c "SELECT post_voucher('V003-REV','PAY-003-REV',DATE '$DAY','冲正 V003 多收手续费 100',
  '[{\"acct\":\"ACC-4001\",\"dr\":100,\"cr\":0},{\"acct\":\"ACC-2001\",\"dr\":0,\"cr\":100}]'::jsonb)"
q -c "SELECT account_no, balance FROM account
      WHERE account_no IN ('ACC-2001','ACC-4001') ORDER BY account_no"
q -c "SELECT (SELECT COUNT(*) FROM voucher) AS vouchers, (SELECT COUNT(*) FROM entry) AS entries"

echo
echo "done"
