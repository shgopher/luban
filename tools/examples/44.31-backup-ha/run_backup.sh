#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/opt/homebrew/opt/mysql/bin:/Users/shgopher/.docker/bin:$PATH
C=mysql-bk
SQL() { docker exec -e MYSQL_PWD='LubanPass123!' "$C" mysql -uroot -N "$@"; }

echo "=== 1. 基础数据（全量备份前） ==="
SQL -e "DROP TABLE IF EXISTS shop.orders;
CREATE TABLE shop.orders (id INT PRIMARY KEY, amount DECIMAL(10,2) NOT NULL, status VARCHAR(16) NOT NULL) ENGINE=InnoDB;
INSERT INTO shop.orders VALUES (1,100.00,'new'),(2,200.00,'new');
SELECT * FROM shop.orders ORDER BY id;"

echo "=== 2. 全量逻辑备份 mysqldump（--single-transaction，记录位点） ==="
docker exec "$C" bash -c "mysqldump -uroot -p'LubanPass123!' --single-transaction --source-data=2 --set-gtid-purged=OFF --routines --triggers shop > /tmp/backup.sql" 2>/dev/null
echo "backup.sql size: $(docker exec "$C" stat -c%s /tmp/backup.sql) bytes"
docker exec "$C" grep -m1 'CHANGE MASTER TO' /tmp/backup.sql || true

echo "=== 3. 切一个新 binlog，记录 PITR 起点 ==="
SQL -e "FLUSH BINARY LOGS; SHOW MASTER STATUS;" 2>/dev/null | tee /tmp/pitr_pos.txt

echo "=== 4. 备份之后的业务写入与变更（记下灾难前终点） ==="
SQL shop -e "INSERT INTO orders VALUES (3,300.00,'new'),(4,400.00,'new'); UPDATE orders SET amount=150.00,status='paid' WHERE id=1; DELETE FROM orders WHERE id=2; SELECT * FROM orders ORDER BY id;"
SQL -e "SHOW MASTER STATUS;" 2>/dev/null | tee /tmp/pitr_stop.txt
read -r STOP_BINLOG STOP_POS STOP_REST < /tmp/pitr_stop.txt

echo "=== 5. 模拟误操作：DROP TABLE orders ==="
SQL shop -e "DROP TABLE orders; SHOW TABLES;"
SQL shop -e "SELECT * FROM orders;" 2>&1 || true

echo "=== 6. 恢复全量备份 ==="
docker exec "$C" bash -c "mysql -uroot -p'LubanPass123!' shop < /tmp/backup.sql" 2>/dev/null
echo "after full restore:"
SQL shop -e "SELECT * FROM orders ORDER BY id;"

echo "=== 7. 用 mysqlbinlog 重放备份后增量（PITR） ==="
read -r BINLOG POS REST < /tmp/pitr_pos.txt
echo "replay: mysqlbinlog --skip-gtids --start-position=$POS $BINLOG"
echo "stop at: $STOP_BINLOG $STOP_POS (灾难发生前)"
docker exec "$C" cat "/var/lib/mysql/$BINLOG" > "/tmp/luban-$BINLOG"
mysqlbinlog --skip-gtids --start-position="$POS" --stop-position="$STOP_POS" "/tmp/luban-$BINLOG" 2>/dev/null | \
  docker exec -i -e MYSQL_PWD='LubanPass123!' "$C" mysql -uroot --binary-mode=1 shop
echo "after PITR:"
SQL shop -e "SELECT * FROM orders ORDER BY id; SELECT COUNT(*), SUM(amount) FROM shop.orders;"
