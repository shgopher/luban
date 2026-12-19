#!/usr/bin/env bash
# 76.0 概论生产版：在 Docker 里用 PostgreSQL 16 把四道闸门跑一遍。
# 跑法：在有 Docker 的 Linux 机器上执行 bash verify.sh（macOS 的 Docker Desktop 亦可）。
# 跑完自动删除容器（trap cleanup），不碰任何真实库。
set -uo pipefail
cd "$(dirname "$0")"

PG=${PG_NAME:-luban760-pg}
IMG=${PG_IMAGE:-postgres:16-alpine}

cleanup() {
  docker rm -f -v "$PG" >/dev/null 2>&1 || true
}
trap cleanup EXIT
cleanup

docker run -d --name "$PG" \
  -e POSTGRES_PASSWORD=ledger -e POSTGRES_DB=ledger -e TZ=Asia/Shanghai \
  "$IMG" >/dev/null || { echo "docker run 失败"; exit 1; }

ready=0
for _ in $(seq 1 60); do
  if docker exec "$PG" psql -U postgres -d ledger -Atqc "SELECT 1" >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 1
done
if [ "$ready" != "1" ]; then
  echo "PostgreSQL 容器未就绪"
  docker logs "$PG" 2>&1 | tail -20
  exit 1
fi

# q：对账本库执行 SQL（ON_ERROR_STOP 让失败路径能拿到非零退出码）
q() { docker exec -i "$PG" psql -U postgres -d ledger -X -v ON_ERROR_STOP=1 "$@"; }

echo "== 0. 环境 =="
docker --version
q -Atc "SELECT 'PostgreSQL ' || current_setting('server_version')"

echo
echo "== 1. 建表并写入 5 张平衡凭证（与原理版同一组数据）=="
q -q -f - < schema.sql || exit 1
q -q -f - < seed.sql || exit 1
q -c "SELECT (SELECT COUNT(*) FROM voucher) AS vouchers, (SELECT COUNT(*) FROM entry) AS entries"
q -c "SELECT account_no, balance FROM account ORDER BY account_no"
q -c "SELECT debit_total, credit_total, diff FROM v_trial"
q -c "SELECT gl_code, gl_bal, detail_bal, diff FROM v_recon ORDER BY gl_code"

echo
echo "== 2. 失败路径 1：借贷不平的 V006（借 500 ≠ 贷 400）=="
out=$(q 2>&1 <<'SQL'
BEGIN;
SELECT post_voucher('V006','BAD-006','不平的凭证',
  '[{"acct":"ACC-1001","dr":500,"cr":0},{"acct":"ACC-2001","dr":0,"cr":400}]'::jsonb);
COMMIT;
SQL
); rc=$?
echo "$out"
echo "(psql exit=$rc，事务整体回滚)"
q -c "SELECT (SELECT COUNT(*) FROM voucher) AS vouchers, (SELECT COUNT(*) FROM entry) AS entries, (SELECT SUM(balance) FROM account) AS balance_sum"

echo
echo "== 3. 失败路径 2：同一业务单号 PAY-001 再提交一次 =="
out=$(q 2>&1 <<'SQL'
BEGIN;
SELECT post_voucher('V007','PAY-001','重复提交',
  '[{"acct":"ACC-1001","dr":10,"cr":0},{"acct":"ACC-2001","dr":0,"cr":10}]'::jsonb);
COMMIT;
SQL
); rc=$?
echo "$out"
echo "(psql exit=$rc，事务整体回滚)"
q -c "SELECT (SELECT COUNT(*) FROM voucher) AS vouchers, (SELECT COUNT(*) FROM entry) AS entries"

echo
echo "== 4. 失败路径 3：绕过凭证给 ACC-2001 余额 +100 → 总分核对报差；回滚后归零 =="
q <<'SQL'
BEGIN;
UPDATE account SET balance = balance + 100 WHERE account_no = 'ACC-2001';
SELECT gl_code, gl_bal, detail_bal, diff AS diff_after_tamper FROM v_recon WHERE gl_code = '2001';
ROLLBACK;
SELECT gl_code, gl_bal, detail_bal, diff AS diff_after_rollback FROM v_recon WHERE gl_code = '2001';
SQL

echo
echo "== 5. 限额闸门：10 个并发请求各 45000，日限额 200000 =="
res=$(docker exec "$PG" bash -c '
  cd /tmp && rm -f out.*
  for i in $(seq 1 10); do
    psql -U postgres -d ledger -Atqc "WITH u AS (UPDATE risk_quota SET used = used + 45000 WHERE customer = '\''C001'\'' AND used + 45000 <= day_limit RETURNING 1) SELECT count(*) FROM u" > out.$i 2>&1 &
  done
  wait
  cat out.* | tr "\n" " "
')
echo "10 个并发连接返回（1=放行，0=拒绝）：$res"
echo "放行 $(echo "$res" | tr ' ' '\n' | grep -c '^1$') 笔"
q -c "SELECT customer, day_limit, used, used <= day_limit AS within_limit FROM risk_quota"

echo
echo "== 6. 收尾：容器即将被 trap 删除 =="
docker ps --filter "name=$PG" --format "container {{.Names}} is running"