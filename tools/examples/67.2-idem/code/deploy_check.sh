#!/usr/bin/env bash
# 67.2 生产版：MySQL 8.4.3 上验证三层防重（入口幂等键 / 状态机条件更新 / 出口唯一约束）
# 前置：容器 luban672-mysql 已启动并可用（见同目录 ../run.sh 或 ../README.md）
set -uo pipefail

C=${LUBAN672_CONTAINER:-luban672-mysql}
DB=${LUBAN672_DB:-luban672}
PASS=${LUBAN672_PASS:-luban672}
RACE_DIR=$(mktemp -d /tmp/luban672-race.XXXXXX)
trap 'rm -rf "$RACE_DIR"' EXIT

sql() { docker exec -e MYSQL_PWD="$PASS" -i "$C" mysql -uroot --table "$DB" -e "$1"; }
banner() { printf '\n===== %s =====\n' "$1"; }

banner "0. 环境"
docker --version
sql "SELECT VERSION() AS mysql_version, @@transaction_isolation AS isolation_level;"

banner "1. 重建库表"
docker exec -e MYSQL_PWD="$PASS" -i "$C" mysql -uroot \
  -e "DROP DATABASE IF EXISTS $DB; CREATE DATABASE $DB CHARACTER SET utf8mb4;"
docker exec -e MYSQL_PWD="$PASS" -i "$C" mysql -uroot --table "$DB" <<'SQL'
CREATE TABLE orders (
  order_id    VARCHAR(32)  NOT NULL,
  status      VARCHAR(16)  NOT NULL,
  amount_cent INT          NOT NULL,
  PRIMARY KEY (order_id)
) ENGINE=InnoDB;

CREATE TABLE idem_records (
  idem_key VARCHAR(64)  NOT NULL,
  result   VARCHAR(255) NOT NULL,
  PRIMARY KEY (idem_key)
) ENGINE=InnoDB;

CREATE TABLE ledger_entries (
  entry_id        BIGINT      NOT NULL AUTO_INCREMENT,
  order_id        VARCHAR(32) NOT NULL,
  channel_txn_no  VARCHAR(64) NOT NULL,
  amount_cent     INT         NOT NULL,
  PRIMARY KEY (entry_id),
  UNIQUE KEY uk_channel_txn (channel_txn_no)
) ENGINE=InnoDB;

CREATE TABLE switches (
  name  VARCHAR(32) NOT NULL,
  value VARCHAR(16) NOT NULL,
  PRIMARY KEY (name)
) ENGINE=InnoDB;

INSERT INTO switches VALUES ('idem_mode', 'enforce');
INSERT INTO orders VALUES
  ('order-1001', 'PAYING', 1000),
  ('order-1002', 'PAYING', 500),
  ('order-1003', 'PAYING', 200),
  ('order-1004', 'PAYING', 300);
SQL
sql "SHOW TABLES;"

banner "2. 正常支付：去重键、状态更新、流水在同一事务提交"
sql "
START TRANSACTION;
INSERT INTO idem_records (idem_key, result)
  VALUES ('PAY:order-1001', '扣款成功，流水号 T20261031001');
UPDATE orders SET status = 'PAID' WHERE order_id = 'order-1001' AND status = 'PAYING';
SELECT ROW_COUNT() AS affected_rows;
INSERT INTO ledger_entries (order_id, channel_txn_no, amount_cent)
  VALUES ('order-1001', 'CH-20261031-001', 1000);
COMMIT;
"
sql "SELECT order_id, status FROM orders WHERE order_id = 'order-1001';
SELECT idem_key, result FROM idem_records WHERE idem_key = 'PAY:order-1001';
SELECT order_id, channel_txn_no, amount_cent FROM ledger_entries WHERE order_id = 'order-1001';"

banner "3. 重复回调（同一个幂等键）：主键冲突，返回首次结果，不再扣款"
sql "INSERT INTO idem_records (idem_key, result)
  VALUES ('PAY:order-1001', '扣款成功，流水号 T20261031001');" || true
sql "SELECT result AS returned_to_caller FROM idem_records WHERE idem_key = 'PAY:order-1001';
SELECT COUNT(*) AS ledger_rows FROM ledger_entries WHERE order_id = 'order-1001';"

banner "4. 换键重放（同一订单、新幂等键）：状态机 affected_rows = 0，整体回滚"
sql "
START TRANSACTION;
INSERT INTO idem_records (idem_key, result)
  VALUES ('PAY:order-1001-retry', '扣款成功，流水号 T20261031001');
UPDATE orders SET status = 'PAID' WHERE order_id = 'order-1001' AND status = 'PAYING';
SELECT ROW_COUNT() AS affected_rows;
ROLLBACK;
"
sql "SELECT COUNT(*) AS retry_key_rows FROM idem_records WHERE idem_key = 'PAY:order-1001-retry';
SELECT COUNT(*) AS ledger_rows FROM ledger_entries WHERE order_id = 'order-1001';"

banner "5. 失败路径 1：去重记录先提交、业务事务回滚（记了没做）"
sql "INSERT INTO idem_records (idem_key, result)
  VALUES ('PAY:order-1002', '扣款成功，流水号 T20261031002');"
sql "
START TRANSACTION;
UPDATE orders SET status = 'PAID' WHERE order_id = 'order-1002' AND status = 'PAYING';
-- 模拟业务写入失败（例如账本写入报错），业务事务回滚；去重记录已经在事务外提交，回不去了
ROLLBACK;
"
sql "SELECT order_id, status FROM orders WHERE order_id = 'order-1002';
SELECT idem_key, result FROM idem_records WHERE idem_key = 'PAY:order-1002';
SELECT COUNT(*) AS ledger_rows FROM ledger_entries WHERE order_id = 'order-1002';"
echo "--- 用同一个幂等键重试：调用方以为成功，钱其实没动 ---"
sql "INSERT INTO idem_records (idem_key, result)
  VALUES ('PAY:order-1002', '扣款成功，流水号 T20261031002');" || true
sql "SELECT result AS returned_to_caller FROM idem_records WHERE idem_key = 'PAY:order-1002';
SELECT COUNT(*) AS ledger_rows FROM ledger_entries WHERE order_id = 'order-1002';"
echo "--- 补偿：删掉误写的去重记录，再用同一事务重做 ---"
sql "DELETE FROM idem_records WHERE idem_key = 'PAY:order-1002';"
sql "
START TRANSACTION;
INSERT INTO idem_records (idem_key, result)
  VALUES ('PAY:order-1002', '扣款成功，流水号 T20261031002');
UPDATE orders SET status = 'PAID' WHERE order_id = 'order-1002' AND status = 'PAYING';
SELECT ROW_COUNT() AS affected_rows;
INSERT INTO ledger_entries (order_id, channel_txn_no, amount_cent)
  VALUES ('order-1002', 'CH-20261031-002', 500);
COMMIT;
"
sql "SELECT order_id, status FROM orders WHERE order_id = 'order-1002';
SELECT COUNT(*) AS ledger_rows FROM ledger_entries WHERE order_id = 'order-1002';"

banner "6. 失败路径 2：前两层都被绕过，出口唯一约束仍拦住同一笔渠道流水"
sql "INSERT INTO ledger_entries (order_id, channel_txn_no, amount_cent)
  VALUES ('order-1001', 'CH-20261031-001', 1000);" || true
sql "SELECT COUNT(*) AS ledger_rows FROM ledger_entries WHERE order_id = 'order-1001';"

banner "7. 并发 1：两个回调同时用同一个幂等键（order-1003）"
(
  docker exec -e MYSQL_PWD="$PASS" -i "$C" mysql -uroot --table "$DB" -e "
START TRANSACTION;
INSERT INTO idem_records (idem_key, result) VALUES ('PAY:order-1003', '扣款成功，流水号 T20261031003');
UPDATE orders SET status = 'PAID' WHERE order_id = 'order-1003' AND status = 'PAYING';
SELECT ROW_COUNT() AS a_update_affected;
DO SLEEP(2);
INSERT INTO ledger_entries (order_id, channel_txn_no, amount_cent) VALUES ('order-1003', 'CH-20261031-003', 200);
COMMIT;
SELECT 'A committed' AS a_result;
" > "$RACE_DIR/a1.out" 2>&1
) &
PID_A=$!
sleep 0.5
docker exec -e MYSQL_PWD="$PASS" -i "$C" mysql -uroot --table "$DB" -e "
START TRANSACTION;
INSERT INTO idem_records (idem_key, result) VALUES ('PAY:order-1003', '扣款成功，流水号 T20261031003');
UPDATE orders SET status = 'PAID' WHERE order_id = 'order-1003' AND status = 'PAYING';
SELECT ROW_COUNT() AS b_update_affected;
COMMIT;
" > "$RACE_DIR/b1.out" 2>&1 || true
wait "$PID_A"
echo "--- 会话 A（先到，持锁 2 秒）---"; cat "$RACE_DIR/a1.out"
echo "--- 会话 B（晚 0.5 秒，等 A 提交后撞主键）---"; cat "$RACE_DIR/b1.out"
sql "SELECT COUNT(*) AS ledger_rows_order_1003 FROM ledger_entries WHERE order_id = 'order-1003';
SELECT idem_key, result FROM idem_records WHERE idem_key = 'PAY:order-1003';"

banner "8. 并发 2：两个回调各用新幂等键，抢同一订单（order-1004）"
(
  docker exec -e MYSQL_PWD="$PASS" -i "$C" mysql -uroot --table "$DB" -e "
START TRANSACTION;
INSERT INTO idem_records (idem_key, result) VALUES ('PAY:order-1004-A', '扣款成功，流水号 T20261031004');
UPDATE orders SET status = 'PAID' WHERE order_id = 'order-1004' AND status = 'PAYING';
SELECT ROW_COUNT() AS a_update_affected;
DO SLEEP(2);
INSERT INTO ledger_entries (order_id, channel_txn_no, amount_cent) VALUES ('order-1004', 'CH-20261031-004', 300);
COMMIT;
SELECT 'A committed' AS a_result;
" > "$RACE_DIR/a2.out" 2>&1
) &
PID_A=$!
sleep 0.5
T0=$(date +%s%N)
docker exec -e MYSQL_PWD="$PASS" -i "$C" mysql -uroot --table "$DB" -e "
START TRANSACTION;
INSERT INTO idem_records (idem_key, result) VALUES ('PAY:order-1004-B', '扣款成功，流水号 T20261031004');
UPDATE orders SET status = 'PAID' WHERE order_id = 'order-1004' AND status = 'PAYING';
SELECT ROW_COUNT() AS b_update_affected;
ROLLBACK;
SELECT 'B rolled back' AS b_result;
" > "$RACE_DIR/b2.out" 2>&1
T1=$(date +%s%N)
wait "$PID_A"
echo "--- 会话 A（先到，持锁 2 秒）---"; cat "$RACE_DIR/a2.out"
echo "--- 会话 B（晚 0.5 秒，等 A 提交后才拿到 0 行）---"; cat "$RACE_DIR/b2.out"
echo "会话 B 从发起到返回耗时: $(( (T1 - T0) / 1000000 )) ms（含被 A 的行锁等待）"
sql "SELECT COUNT(*) AS ledger_rows_order_1004 FROM ledger_entries WHERE order_id = 'order-1004';
SELECT COUNT(*) AS b_key_left FROM idem_records WHERE idem_key = 'PAY:order-1004-B';"

banner "9. 可退：降级开关（跳过入口去重，只靠状态机 + 唯一约束）"
sql "SELECT name, value FROM switches WHERE name = 'idem_mode';
UPDATE switches SET value = 'degrade' WHERE name = 'idem_mode';
SELECT name, value FROM switches WHERE name = 'idem_mode';"
sql "
START TRANSACTION;
UPDATE orders SET status = 'PAID' WHERE order_id = 'order-1001' AND status = 'PAYING';
SELECT ROW_COUNT() AS affected_rows;
ROLLBACK;
"
sql "SELECT COUNT(*) AS ledger_rows_order_1001 FROM ledger_entries WHERE order_id = 'order-1001';
UPDATE switches SET value = 'enforce' WHERE name = 'idem_mode';
SELECT name, value FROM switches WHERE name = 'idem_mode';"

banner "10. 收尾：各订单账本条数"
sql "SELECT o.order_id, o.status, COUNT(l.entry_id) AS ledger_rows
FROM orders o LEFT JOIN ledger_entries l ON l.order_id = o.order_id
GROUP BY o.order_id, o.status ORDER BY o.order_id;"