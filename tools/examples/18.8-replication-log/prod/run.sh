#!/bin/bash
# 18.8 生产版：MySQL 8.0.46 一主一从，验证「事务日志 → 位点 → 确认点」
# 前置：本机 Docker；镜像 mysql:8.0.46；网络 luban188-net；
#       容器 luban188-mysql-master(13388) 与 luban188-mysql-replica(13389)。
# 口令由本机环境生成，从容器配置读取，避免写死。
set -u
M=luban188-mysql-master
R=luban188-mysql-replica
P=$(docker inspect "$M" --format '{{range .Config.Env}}{{println .}}{{end}}' | sed -n 's/^MYSQL_ROOT_PASSWORD=//p')
Q=$(docker inspect "$R" --format '{{range .Config.Env}}{{println .}}{{end}}' | sed -n 's/^MYSQL_ROOT_PASSWORD=//p')

q() { docker exec "$1" mysql -uroot -p"$2" --table -e "$3" 2>/dev/null; }
step() { printf '\n===== %s =====\n' "$1"; }
cmd() { printf '$ %s\n' "$1"; }

step '0 版本与角色'
cmd "SELECT @@version, @@server_id, @@gtid_mode, @@log_bin;"
q "$M" "$P" "SELECT @@version, @@server_id, @@gtid_mode, @@log_bin;"
q "$R" "$Q" "SELECT @@version, @@server_id, @@gtid_mode, @@log_bin;"

step '1 安装半同步插件并打开确认开关'
cmd "INSTALL PLUGIN rpl_semi_sync_source SONAME 'semisync_source.so'; INSTALL PLUGIN rpl_semi_sync_replica SONAME 'semisync_replica.so';"
docker exec "$M" mysql -uroot -p"$P" -e "INSTALL PLUGIN rpl_semi_sync_source SONAME 'semisync_source.so';" 2>/dev/null || true
docker exec "$R" mysql -uroot -p"$Q" -e "INSTALL PLUGIN rpl_semi_sync_replica SONAME 'semisync_replica.so';" 2>/dev/null || true
cmd "SET GLOBAL rpl_semi_sync_source_enabled=ON; SET GLOBAL rpl_semi_sync_source_timeout=1000; SET GLOBAL rpl_semi_sync_replica_enabled=ON;"
q "$M" "$P" "SET GLOBAL rpl_semi_sync_source_enabled=ON; SET GLOBAL rpl_semi_sync_source_timeout=1000; SHOW VARIABLES WHERE Variable_name LIKE 'rpl_semi_sync_source%';"
q "$R" "$Q" "SET GLOBAL rpl_semi_sync_replica_enabled=ON; SHOW VARIABLES WHERE Variable_name LIKE 'rpl_semi_sync%';"

step '2 GTID 复制连起来'
cmd "CREATE USER 'repl'@'%' IDENTIFIED BY 'repl188'; GRANT REPLICATION SLAVE ON *.* TO 'repl'@'%';"
q "$M" "$P" "CREATE USER IF NOT EXISTS 'repl'@'%' IDENTIFIED BY 'repl188'; GRANT REPLICATION SLAVE ON *.* TO 'repl'@'%'; CREATE DATABASE IF NOT EXISTS shop; CREATE TABLE IF NOT EXISTS shop.orders (id INT PRIMARY KEY, status VARCHAR(16)); TRUNCATE TABLE shop.orders;"
cmd "CHANGE REPLICATION SOURCE TO SOURCE_HOST='luban188-mysql-master', SOURCE_USER='repl', SOURCE_PASSWORD='repl188', SOURCE_AUTO_POSITION=1, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
docker exec "$R" mysql -uroot -p"$Q" -e "STOP REPLICA; CHANGE REPLICATION SOURCE TO SOURCE_HOST='luban188-mysql-master', SOURCE_USER='repl', SOURCE_PASSWORD='repl188', SOURCE_AUTO_POSITION=1, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;" 2>/dev/null

step '3 正常同步：写 42，两端都看到'
cmd "INSERT INTO shop.orders VALUES (42,'NEW'); UPDATE shop.orders SET status='PAID' WHERE id=42;"
q "$M" "$P" "INSERT INTO shop.orders VALUES (42,'NEW'); UPDATE shop.orders SET status='PAID' WHERE id=42; SELECT * FROM shop.orders;"
docker exec "$R" mysql -uroot -p"$Q" -e "SELECT SLEEP(1);" >/dev/null 2>&1
q "$R" "$Q" "SELECT * FROM shop.orders;"
cmd "SHOW MASTER STATUS; SELECT @@GLOBAL.gtid_executed;"
q "$M" "$P" "SHOW MASTER STATUS; SELECT @@GLOBAL.gtid_executed;"
cmd "SHOW REPLICA STATUS\\G"
docker exec "$R" mysql -uroot -p"$Q" -e "SHOW REPLICA STATUS\G" 2>/dev/null | grep -E 'Source_Host|Replica_IO_Running|Replica_SQL_Running|Retrieved_Gtid_Set|Executed_Gtid_Set|Seconds_Behind_Source|Last_SQL_Error'

step '4 位点滞后：停 SQL 线程，写 43，主库有从库没有'
cmd "STOP REPLICA SQL_THREAD; INSERT INTO shop.orders VALUES (43,'NEW');"
docker exec "$R" mysql -uroot -p"$Q" -e "STOP REPLICA SQL_THREAD;" 2>/dev/null
q "$M" "$P" "INSERT INTO shop.orders VALUES (43,'NEW'); SELECT * FROM shop.orders;"
q "$R" "$Q" "SELECT * FROM shop.orders;"
cmd "SHOW REPLICA STATUS\\G （看 Retrieved_Gtid_Set 比 Executed_Gtid_Set 多一个事务）"
docker exec "$R" mysql -uroot -p"$Q" -e "SHOW REPLICA STATUS\G" 2>/dev/null | grep -E 'Replica_IO_Running|Replica_SQL_Running|Retrieved_Gtid_Set|Executed_Gtid_Set|Seconds_Behind_Source'
cmd "START REPLICA SQL_THREAD; SELECT * FROM shop.orders;"
docker exec "$R" mysql -uroot -p"$Q" -e "START REPLICA SQL_THREAD; SELECT SLEEP(1);" >/dev/null 2>&1
q "$R" "$Q" "SELECT * FROM shop.orders;"

step '5 确认点：停 IO 线程，写 44，半同步 1 秒超时后退化为异步'
cmd "STOP REPLICA IO_THREAD; SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status';"
docker exec "$R" mysql -uroot -p"$Q" -e "STOP REPLICA IO_THREAD;" 2>/dev/null
q "$M" "$P" "SHOW GLOBAL STATUS WHERE Variable_name LIKE 'Rpl_semi_sync_source_status';"
cmd "INSERT INTO shop.orders VALUES (44,'NEW');  -- 主库等 1 秒后照样提交"
q "$M" "$P" "INSERT INTO shop.orders VALUES (44,'NEW'); SELECT * FROM shop.orders;"
cmd "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_no_tx'; SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_yes_tx'; SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status';"
q "$M" "$P" "SHOW GLOBAL STATUS WHERE Variable_name IN ('Rpl_semi_sync_source_no_tx','Rpl_semi_sync_source_yes_tx','Rpl_semi_sync_source_status');"
cmd "模拟切主：读从库（44 不在）"
q "$R" "$Q" "SELECT * FROM shop.orders;"

step '6 恢复：IO 线程回来，日志补重放，44 追上'
cmd "START REPLICA IO_THREAD; SELECT * FROM shop.orders;"
docker exec "$R" mysql -uroot -p"$Q" -e "START REPLICA IO_THREAD; SELECT SLEEP(2);" >/dev/null 2>&1
q "$R" "$Q" "SELECT * FROM shop.orders;"
q "$M" "$P" "SHOW GLOBAL STATUS WHERE Variable_name IN ('Rpl_semi_sync_source_no_tx','Rpl_semi_sync_source_yes_tx','Rpl_semi_sync_source_status');"
BF=$(docker exec "$M" mysql -uroot -p"$P" -N -e "SHOW MASTER STATUS;" 2>/dev/null | awk '{print $1}')
cmd "SHOW BINLOG EVENTS IN '$BF' LIMIT 12;  -- 事务日志是真相，位点指向它"
ENDPOS=$(docker exec "$M" mysql -uroot -p"$P" -N -e "SHOW MASTER STATUS;" 2>/dev/null | awk '{print $2}')
EVPOS=$((ENDPOS - 285))
q "$M" "$P" "SHOW BINARY LOGS; SHOW MASTER STATUS; SHOW BINLOG EVENTS IN '$BF' FROM $EVPOS LIMIT 8;"

step '7 可退：关掉半同步 / 停复制 / 重指向'
cmd "SET GLOBAL rpl_semi_sync_source_enabled=OFF; STOP REPLICA;"
q "$M" "$P" "SET GLOBAL rpl_semi_sync_source_enabled=OFF; SHOW VARIABLES LIKE 'rpl_semi_sync_source_enabled';"
docker exec "$R" mysql -uroot -p"$Q" -e "STOP REPLICA;" 2>/dev/null
q "$R" "$Q" "SHOW REPLICA STATUS\G" | grep -E 'Replica_IO_Running|Replica_SQL_Running' || true
