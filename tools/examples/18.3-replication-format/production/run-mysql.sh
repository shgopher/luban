#!/bin/bash
# 18.3 生产版 A：MySQL 8.0.46 真实 binlog，看 STATEMENT / ROW / MINIMAL 三种记录。
# 用法：bash run-mysql.sh <容器名> <宿主端口> <root口令>
# 前置：镜像 mysql:8.0.46；脚本只 CREATE/INSERT/UPDATE 与 SET GLOBAL，不删容器、不删库。
set -u
CN="${1:-luban183-mysql}"
PORT="${2:-13383}"
PW="${3:-luban183Pass}"
q() { docker exec "$CN" mysql -uroot -p"$PW" -N -e "$1" 2>/dev/null; }
step() { printf '\n===== %s =====\n' "$1"; }
cmd() { printf '$ %s\n' "$1"; }

step '0 版本与当前日志格式'
q 'SET GLOBAL binlog_format=STATEMENT; SET GLOBAL binlog_row_image=FULL;'
cmd 'SET GLOBAL binlog_format=STATEMENT; SET GLOBAL binlog_row_image=FULL; SELECT @@version; SHOW VARIABLES WHERE Variable_name IN ("log_bin","binlog_format","binlog_row_image");'
docker exec "$CN" mysql -uroot -p"$PW" --table -e "SELECT @@version;" 2>/dev/null
docker exec "$CN" mysql -uroot -p"$PW" --table -e "SHOW VARIABLES WHERE Variable_name IN ('log_bin','binlog_format','binlog_row_image');" 2>/dev/null

step '1 STATEMENT：binlog 里只有一条 SQL 文本'
q "CREATE DATABASE IF NOT EXISTS shop; DROP TABLE IF EXISTS shop.orders; CREATE TABLE shop.orders(id INT PRIMARY KEY, status VARCHAR(16), score INT, changed_at DATETIME(6)); INSERT INTO shop.orders VALUES(42,'open',81,NOW(6)); FLUSH BINARY LOGS;"
BF=$(q 'SHOW MASTER STATUS;' | awk '{print $1}')
cmd "UPDATE shop.orders SET status='closed', score=RAND(), changed_at=NOW(6) WHERE id=42;"
q "UPDATE shop.orders SET status='closed', score=RAND(), changed_at=NOW(6) WHERE id=42;"
cmd "docker cp $CN:/var/lib/mysql/$BF /tmp/183-$BF ; mysqlbinlog -vv /tmp/183-$BF | grep -A2 -B2 'UPDATE shop'"
docker cp "$CN:/var/lib/mysql/$BF" "/tmp/183-$BF" >/dev/null
mysqlbinlog -vv "/tmp/183-$BF" 2>/dev/null | grep -A2 -B2 'UPDATE shop'

step '2 同一句在 3 秒后重放：NOW(6) 与 RAND() 都重新求值'
q "DROP TABLE IF EXISTS shop.orders_replica; CREATE TABLE shop.orders_replica(id INT PRIMARY KEY, status VARCHAR(16), score INT, changed_at DATETIME(6)); INSERT INTO shop.orders_replica VALUES(42,'open',81,NOW(6)); SELECT SLEEP(3); UPDATE shop.orders_replica SET status='closed', score=RAND(), changed_at=NOW(6) WHERE id=42;"
cmd "SELECT * FROM shop.orders; SELECT * FROM shop.orders_replica;  -- changed_at 相差约 3 秒"
docker exec "$CN" mysql -uroot -p"$PW" --table -e "SELECT * FROM shop.orders; SELECT * FROM shop.orders_replica;" 2>/dev/null

step '3 ROW：binlog 里是前后镜像，RAND() 不再求值'
cmd 'SET GLOBAL binlog_format=ROW; FLUSH BINARY LOGS;'
q 'SET GLOBAL binlog_format=ROW; FLUSH BINARY LOGS;'
BF=$(q 'SHOW MASTER STATUS;' | awk '{print $1}')
cmd "UPDATE shop.orders SET status='paid', score=77 WHERE id=42;"
q "UPDATE shop.orders SET status='paid', score=77 WHERE id=42;"
cmd "docker cp $CN:/var/lib/mysql/$BF /tmp/183-$BF ; mysqlbinlog -vv /tmp/183-$BF | grep -E '###|UPDATE_ROWS|Table_map'"
docker cp "$CN:/var/lib/mysql/$BF" "/tmp/183-$BF" >/dev/null
mysqlbinlog -vv "/tmp/183-$BF" 2>/dev/null | grep -E '^###|Update_rows:|Table_map:'

step '4 MINIMAL：只记主键与改动的列，before 镜像不完整'
cmd 'SET GLOBAL binlog_row_image=MINIMAL; FLUSH BINARY LOGS;'
q 'SET GLOBAL binlog_row_image=MINIMAL; FLUSH BINARY LOGS;'
BF=$(q 'SHOW MASTER STATUS;' | awk '{print $1}')
cmd "UPDATE shop.orders SET status='shipped' WHERE id=42;"
q "UPDATE shop.orders SET status='shipped' WHERE id=42;"
cmd "docker cp $CN:/var/lib/mysql/$BF /tmp/183-$BF ; mysqlbinlog -vv /tmp/183-$BF | grep -E '###|UPDATE_ROWS|Table_map'"
docker cp "$CN:/var/lib/mysql/$BF" "/tmp/183-$BF" >/dev/null
mysqlbinlog -vv "/tmp/183-$BF" 2>/dev/null | grep -E '^###|Update_rows:|Table_map:'

step '5 没有主键的行定位：执行计划走全表'
q "CREATE TABLE IF NOT EXISTS shop.orders_nopk(id INT, status VARCHAR(16), score INT); TRUNCATE TABLE shop.orders_nopk; INSERT INTO shop.orders_nopk VALUES(1,'open',42),(2,'open',7),(3,'open',42),(4,'open',9);"
cmd "EXPLAIN UPDATE shop.orders_nopk SET status='x' WHERE score=42;"
docker exec "$CN" mysql -uroot -p"$PW" --table -e "EXPLAIN UPDATE shop.orders_nopk SET status='x' WHERE score=42;" 2>/dev/null

step '6 可退：参数恢复原值'
cmd 'SET GLOBAL binlog_row_image=FULL; SET GLOBAL binlog_format=STATEMENT;'
q 'SET GLOBAL binlog_row_image=FULL; SET GLOBAL binlog_format=STATEMENT;'
docker exec "$CN" mysql -uroot -p"$PW" --table -e "SHOW VARIABLES WHERE Variable_name IN ('binlog_format','binlog_row_image');" 2>/dev/null
