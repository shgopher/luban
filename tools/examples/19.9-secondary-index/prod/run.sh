#!/bin/sh
# 19.9 生产版复跑脚本：C=${MYSQL_CONTAINER:-luban199-mysql-local}
# 用法：MYSQL_CONTAINER=<容器名> sh run.sh
C=${MYSQL_CONTAINER:-luban199-mysql-local}
q() {
  label=$1
  sql=$2
  echo "--- $label ---"
  echo "SQL> $sql"
  docker exec -i -e MYSQL_PWD=luban199 "$C" mysql -uroot --batch luban199 -e "$sql" 2>&1 || true
}

q 'A1 全局索引：一次点查命中一个索引分区' \
  "EXPLAIN SELECT order_no,user_id,order_id FROM idx_order_no WHERE order_no='A-1002-05'"

q 'A2 本地索引：同样的按 order_no 查，四个分区都要扫' \
  "EXPLAIN SELECT user_id,order_no,order_id FROM idx_order_no_local WHERE order_no='A-1002-05'"

q 'A3 全局索引回表：拿索引里的定位回主表（按分区键点查）' \
  "EXPLAIN SELECT order_no,status FROM orders WHERE user_id=1002 AND order_id=5"

q 'A4 全局唯一：同一 order_no 第二次插入被拒' \
  "INSERT IGNORE INTO idx_order_no VALUES ('DUP-1',1001,91,1,NOW()); INSERT INTO idx_order_no VALUES ('DUP-1',1002,92,1,NOW())"

q 'A5 本地索引只管片内唯一：两片各自插入成功' \
  "INSERT IGNORE INTO idx_order_no_local VALUES (1001,'DUP-1',91),(1002,'DUP-1',92); SELECT user_id,order_no,order_id FROM idx_order_no_local WHERE order_no='DUP-1'"

q 'A6 范围查：本地索引表带 BETWEEN 仍然扫全部分区' \
  "EXPLAIN SELECT user_id,order_no,order_id FROM idx_order_no_local WHERE order_no BETWEEN 'A-1001-01' AND 'A-1002-05'"

q 'B1 索引滞后：主表版本变成 2，索引快照仍是 1' \
  "UPDATE orders SET version=2,status='PAID' WHERE user_id=1002 AND order_id=5; UPDATE idx_order_no SET indexed_at=NOW()-INTERVAL 1 HOUR WHERE order_no='A-1002-05'; SELECT i.order_no,i.version AS idx_version,o.version AS row_version,o.status,CASE WHEN i.version<>o.version THEN 'STALE_INDEX' ELSE 'OK' END AS verdict,TIMESTAMPDIFF(SECOND,i.indexed_at,NOW()) AS lag_seconds FROM idx_order_no i JOIN orders o ON o.user_id=i.user_id AND o.order_id=i.order_id WHERE i.order_no='A-1002-05'"

q 'B2 索引命中但数据不存在：孤儿索引回表为空' \
  "INSERT IGNORE INTO idx_order_no VALUES ('GHOST-1',1001,999,1,NOW()); SELECT i.order_no,i.user_id,i.order_id,o.order_id AS row_order_id FROM idx_order_no i LEFT JOIN orders o ON o.user_id=i.user_id AND o.order_id=i.order_id WHERE i.order_no='GHOST-1'"

q 'B3 查询侧二次校验：只返回版本一致的行' \
  "SELECT i.order_no,o.status FROM idx_order_no i JOIN orders o ON o.user_id=i.user_id AND o.order_id=i.order_id WHERE i.order_no IN ('A-1002-04','A-1002-05') AND i.version=o.version"

q 'B4 漏写索引：主表有、索引没有，对账 SQL 找出来' \
  "INSERT IGNORE INTO orders VALUES (1003,7,'A-1003-07',1,'NEW'); SELECT i.order_no AS idx_hit FROM idx_order_no i WHERE i.order_no='A-1003-07'; SELECT o.order_no AS missing_in_index FROM orders o LEFT JOIN idx_order_no i ON i.order_no=o.order_no WHERE i.order_no IS NULL"

q 'C1 可退：把全局索引表改名为 disabled，应用侧退回按 user_id 查（再改名即恢复）' \
  "RENAME TABLE idx_order_no TO idx_order_no_disabled; SHOW TABLES LIKE 'idx_order_no%'; RENAME TABLE idx_order_no_disabled TO idx_order_no; SHOW TABLES LIKE 'idx_order_no%'"
