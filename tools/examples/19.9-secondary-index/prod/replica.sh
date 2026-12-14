#!/bin/sh
# 19.9 补测：一主一从下「同库同事务写完，从库读仍滞后」的真实回显。
# 用法：sh replica.sh；容器名固定 luban199-mysql-master / luban199-mysql-replica。
M=luban199-mysql-master
R=luban199-mysql-replica
PWD=luban199
qm() { sql=$1; echo "SQL@master> $sql"; docker exec -i -e MYSQL_PWD=$PWD "$M" mysql -uroot --batch luban199rep -e "$sql" 2>&1 || true; }
qr() { sql=$1; echo "SQL@replica> $sql"; docker exec -i -e MYSQL_PWD=$PWD "$R" mysql -uroot --batch luban199rep -e "$sql" 2>&1 || true; }

echo '--- R0 主库建复制账号、业务表和初始行 ---'
docker exec -i -e MYSQL_PWD=$PWD "$M" mysql -uroot --batch -e \
  "CREATE USER IF NOT EXISTS 'repl'@'%' IDENTIFIED BY 'repl123'; GRANT REPLICATION SLAVE ON *.* TO 'repl'@'%'; CREATE DATABASE IF NOT EXISTS luban199rep; USE luban199rep; CREATE TABLE IF NOT EXISTS orders (order_no VARCHAR(32) PRIMARY KEY, version INT NOT NULL, status VARCHAR(16) NOT NULL); CREATE TABLE IF NOT EXISTS idx_order_no (order_no VARCHAR(32) PRIMARY KEY, user_id BIGINT NOT NULL, version INT NOT NULL); INSERT IGNORE INTO orders VALUES ('A-1002-05',1,'NEW'); INSERT IGNORE INTO idx_order_no VALUES ('A-1002-05',1002,1);"
qm "SELECT 'master-init' AS src, o.version, o.status, i.version AS idx_version FROM orders o JOIN idx_order_no i USING(order_no) WHERE o.order_no='A-1002-05'"

echo '--- R1 配置复制并等从库追平初始行 ---'
docker exec -i -e MYSQL_PWD=$PWD "$R" mysql -uroot --batch -e \
  "CHANGE REPLICATION SOURCE TO SOURCE_HOST='master',SOURCE_PORT=3306,SOURCE_USER='repl',SOURCE_PASSWORD='repl123',SOURCE_AUTO_POSITION=1,GET_SOURCE_PUBLIC_KEY=1; START REPLICA;" 2>&1 || true
for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
  v=$(docker exec -e MYSQL_PWD=$PWD "$R" mysql -uroot -N -e "SELECT version FROM luban199rep.orders WHERE order_no='A-1002-05'" 2>/dev/null)
  [ "$v" = "1" ] && break
  sleep 1
done
qr "SELECT 'replica-init' AS src, o.version, o.status, i.version AS idx_version FROM orders o JOIN idx_order_no i USING(order_no) WHERE o.order_no='A-1002-05'"

echo '--- R2 停掉从库 SQL 线程，模拟重放落后 ---'
docker exec -i -e MYSQL_PWD=$PWD "$R" mysql -uroot --batch -e "STOP REPLICA SQL_THREAD;" 2>&1 || true
docker exec -e MYSQL_PWD=$PWD "$R" mysql -uroot --batch -e 'SHOW REPLICA STATUS\G' | grep -E 'Replica_IO_Running:|Replica_SQL_Running:'

echo '--- R3 主库同库同事务改主表和索引，然后提交 ---'
qm "BEGIN; UPDATE orders SET version=2,status='PAID' WHERE order_no='A-1002-05'; UPDATE idx_order_no SET version=2 WHERE order_no='A-1002-05'; COMMIT; SELECT 'master-committed' AS src, o.version, o.status, i.version AS idx_version FROM orders o JOIN idx_order_no i USING(order_no) WHERE o.order_no='A-1002-05'"

echo '--- R4 从库读：索引和主表都还是提交前的版本 ---'
qr "SELECT 'replica-lagging' AS src, o.version, o.status, i.version AS idx_version FROM orders o JOIN idx_order_no i USING(order_no) WHERE o.order_no='A-1002-05'"

echo '--- R5 恢复从库重放，追平后再读 ---'
docker exec -i -e MYSQL_PWD=$PWD "$R" mysql -uroot --batch -e "START REPLICA SQL_THREAD;" 2>&1 || true
for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
  v=$(docker exec -e MYSQL_PWD=$PWD "$R" mysql -uroot -N -e "SELECT version FROM luban199rep.orders WHERE order_no='A-1002-05'" 2>/dev/null)
  [ "$v" = "2" ] && break
  sleep 1
done
qr "SELECT 'replica-caughtup' AS src, o.version, o.status, i.version AS idx_version FROM orders o JOIN idx_order_no i USING(order_no) WHERE o.order_no='A-1002-05'"
docker exec -e MYSQL_PWD=$PWD "$R" mysql -uroot --batch -e 'SHOW REPLICA STATUS\G' | grep -E 'Replica_IO_Running:|Replica_SQL_Running:|Seconds_Behind_Source:'
