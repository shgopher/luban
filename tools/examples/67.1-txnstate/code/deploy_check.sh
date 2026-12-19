#!/bin/bash
# 67.1 生产版：MySQL 8.4.13 把「单据 + 状态机白名单 + 流水」落到数据库
# 前置：mysql:8.4.13 已起在 127.0.0.1:13367（见 README 的 docker run 命令）
set -u
export MYSQL_PWD=luban671
M="mysql -h127.0.0.1 -P13367 -uroot --default-character-set=utf8mb4 -t"
MN="mysql -h127.0.0.1 -P13367 -uroot --default-character-set=utf8mb4 -N -B"
cd "$(dirname "$0")"

echo "## 0) 版本与连通性"
$M -e "SELECT VERSION() AS mysql_version, @@transaction_isolation AS isolation_level;"
echo

echo "## 1) 建表：单据 payments、状态白名单 txn_transitions、流水 payment_flows（只增不改）"
$M <<'SQL'
DROP DATABASE IF EXISTS txn;
CREATE DATABASE txn CHARACTER SET utf8mb4;
USE txn;

CREATE TABLE payments (
  pay_no      VARCHAR(32) PRIMARY KEY,
  amount_cent INT NOT NULL,
  status      VARCHAR(16) NOT NULL,
  version     INT NOT NULL DEFAULT 0,
  updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

CREATE TABLE txn_transitions (
  from_status VARCHAR(16) NOT NULL,
  to_status   VARCHAR(16) NOT NULL,
  PRIMARY KEY (from_status, to_status)
);
INSERT INTO txn_transitions VALUES
 ('INIT','PAYING'),('INIT','CLOSED'),
 ('PAYING','PAID'),('PAYING','PAY_FAILED'),
 ('PAID','REFUNDING'),('PAID','SETTLED'),
 ('REFUNDING','REFUNDED'),('REFUNDING','REFUND_FAILED');

CREATE TABLE payment_flows (
  flow_id     BIGINT AUTO_INCREMENT PRIMARY KEY,
  pay_no      VARCHAR(32) NOT NULL,
  from_status VARCHAR(16) NOT NULL,
  to_status   VARCHAR(16) NOT NULL,
  reason      VARCHAR(64) NOT NULL,
  created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE channel_flows (
  channel_flow_no VARCHAR(32) PRIMARY KEY,
  pay_no          VARCHAR(32) NOT NULL,
  amount_cent     INT NOT NULL,
  created_at      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

DELIMITER //
CREATE PROCEDURE move_doc(IN p_pay VARCHAR(32), IN p_to VARCHAR(16), IN p_reason VARCHAR(64))
BEGIN
  DECLARE v_from VARCHAR(16) DEFAULT NULL;
  DECLARE EXIT HANDLER FOR SQLEXCEPTION
  BEGIN
    ROLLBACK;
    RESIGNAL;
  END;
  START TRANSACTION;
  SELECT status INTO v_from FROM payments WHERE pay_no = p_pay FOR UPDATE;
  IF v_from IS NULL THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '单据不存在';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM txn_transitions
                 WHERE from_status = v_from AND to_status = p_to) THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '非法状态迁移';
  END IF;
  UPDATE payments SET status = p_to, version = version + 1 WHERE pay_no = p_pay;
  INSERT INTO payment_flows(pay_no, from_status, to_status, reason)
    VALUES (p_pay, v_from, p_to, p_reason);
  COMMIT;
END//
DELIMITER ;

INSERT INTO payments(pay_no, amount_cent, status) VALUES
 ('P1', 10000, 'INIT'), ('P2', 8800, 'INIT');
SQL
echo "表数量=$($MN -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='txn';")"
$M -e "SELECT pay_no,amount_cent,status,version FROM txn.payments ORDER BY pay_no;"
echo

echo "## 2) 正常链路与失败路径 1：白名单拦住三次非法迁移"
$M -e "CALL txn.move_doc('P1','PAYING','发起支付');"
$M -e "CALL txn.move_doc('P1','PAID','渠道回调成功');"
$M -e "SELECT pay_no,status,version FROM txn.payments WHERE pay_no='P1';"
echo "-- PAID 状态下试图退回 PAYING（乱序回调）："
$M -e "CALL txn.move_doc('P1','PAYING','乱序回调');" 2>&1 || true
$M -e "SELECT pay_no,status,version FROM txn.payments WHERE pay_no='P1';"
echo "此刻流水条数=$($MN -e "SELECT COUNT(*) FROM txn.payment_flows;")"
$M -e "CALL txn.move_doc('P1','REFUNDING','用户申请退款');"
$M -e "CALL txn.move_doc('P1','REFUNDED','退款回调成功');"
$M -e "CALL txn.move_doc('P2','CLOSED','超时关单');"
echo "-- REFUNDED -> PAID（已退款又支付）："
$M -e "CALL txn.move_doc('P1','PAID','已退款又支付');" 2>&1 || true
echo "-- CLOSED -> PAID（已关单又支付）："
$M -e "CALL txn.move_doc('P2','PAID','已关单又支付');" 2>&1 || true
$M -e "SELECT pay_no,status,version FROM txn.payments ORDER BY pay_no;
       SELECT flow_id,pay_no,from_status,to_status,reason FROM txn.payment_flows ORDER BY flow_id;"
echo "流水总条数=$($MN -e "SELECT COUNT(*) FROM txn.payment_flows;")"
echo

echo "## 3) 失败路径 2：渠道重复回调被唯一键拦住（不会多记一条渠道流水）"
$M -e "INSERT INTO txn.channel_flows(channel_flow_no,pay_no,amount_cent)
       VALUES ('CH20261218001','P1',10000);"
$M -e "INSERT INTO txn.channel_flows(channel_flow_no,pay_no,amount_cent)
       VALUES ('CH20261218001','P1',10000);" 2>&1 || true
$M -e "SELECT channel_flow_no,pay_no,amount_cent FROM txn.channel_flows;"
echo "渠道流水条数=$($MN -e "SELECT COUNT(*) FROM txn.channel_flows;")"
echo

echo "## 4) 可退演练（dry-run）：事务内改单 + 写流水，ROLLBACK 后两边都不留痕"
$M <<'SQL'
USE txn;
START TRANSACTION;
UPDATE payments SET status='PAID' WHERE pay_no='P1';
INSERT INTO payment_flows(pay_no,from_status,to_status,reason)
  VALUES ('P1','REFUNDED','PAID','回滚演练');
SELECT '事务内' AS stage, pay_no, status FROM payments WHERE pay_no='P1';
ROLLBACK;
SELECT 'ROLLBACK后' AS stage, pay_no, status FROM payments WHERE pay_no='P1';
SELECT COUNT(*) AS flow_count_after_rollback FROM payment_flows;
SQL