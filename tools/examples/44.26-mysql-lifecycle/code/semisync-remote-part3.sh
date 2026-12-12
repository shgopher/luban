#!/usr/bin/env bash
# 半同步实验第三次：重新对位到当前 binlog 位点后建库，做确认/降级/切主。
set -u
export MYSQL_PWD='Luban4426!'
Q() { mysql --protocol=TCP -h127.0.0.1 -P33401 -uroot -N -e "$1" 2>&1; }
R() { mysql --protocol=TCP -h127.0.0.1 -P33403 -uroot -N -e "$1" 2>&1; }
ready1() { for i in $(seq 1 60); do Q 'SELECT 1' >/dev/null 2>&1 && return 0; sleep 2; done; echo SRC_TIMEOUT; }

echo '===== Q1 源库/复制重新对位 ====='
ready1
Q "SET GLOBAL rpl_semi_sync_source_enabled=ON"
Q "SET GLOBAL rpl_semi_sync_source_timeout=3000"
Q "SET GLOBAL rpl_semi_sync_source_wait_for_replica_count=1"
ST=$(Q "SHOW MASTER STATUS")
F=$(echo "$ST" | awk '{print $1}')
P=$(echo "$ST" | awk '{print $2}')
echo "SOURCE_BINLOG=$F POS=$P"
R "SET GLOBAL rpl_semi_sync_replica_enabled=ON"
R "STOP REPLICA"
R "CHANGE REPLICATION SOURCE TO SOURCE_HOST='luban4426-m1', SOURCE_PORT=3306, SOURCE_USER='repl', SOURCE_PASSWORD='Repl4426!', SOURCE_LOG_FILE='$F', SOURCE_LOG_POS=$P"
R "START REPLICA"
sleep 3
R "SHOW REPLICA STATUS\G" | grep -E 'Replica_IO_Running|Replica_SQL_Running|Last_IO_Error|Last_SQL_Error' || true
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status'"
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_clients'"

echo '===== Q2 建库建表并确认复制 ====='
Q "CREATE DATABASE IF NOT EXISTS luban4426c"
Q "CREATE TABLE IF NOT EXISTS luban4426c.semi_t (id INT PRIMARY KEY, note VARCHAR(64))"
sleep 2
R "SHOW DATABASES LIKE 'luban4426c'"
R "SHOW CREATE TABLE luban4426c.semi_t\G" | head -8

echo '===== Q3 半同步写入：yes_tx 增加，从库立即可见 ====='
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_yes_tx'"
Q "INSERT INTO luban4426c.semi_t VALUES (1,'acked-by-semi-sync')"
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_yes_tx'"
R "SELECT * FROM luban4426c.semi_t"

echo '===== Q4 失败路径：停从库 IO 线程，主库等 3 秒后退化异步 ====='
R "STOP REPLICA IO_THREAD"
/usr/bin/time -f 'elapsed=%e s' mysql --protocol=TCP -h127.0.0.1 -P33401 -uroot -N -e "INSERT INTO luban4426c.semi_t VALUES (2,'degraded-to-async')" 2>&1
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status'"
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_no_tx'"
R "SELECT * FROM luban4426c.semi_t"

echo '===== Q5 恢复 IO 线程，追平后半同步重新 ON ====='
R "START REPLICA IO_THREAD"
sleep 4
R "SELECT * FROM luban4426c.semi_t"
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status'"
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_clients'"

echo '===== Q6 切主：停源库（不删容器），从库持全部已确认事务并写入 ====='
docker stop luban4426-m1 >/dev/null && echo SOURCE_STOPPED
R "STOP REPLICA"
R "SELECT * FROM luban4426c.semi_t"
R "SHOW MASTER STATUS"
R "SET GLOBAL super_read_only=OFF"
R "INSERT INTO luban4426c.semi_t VALUES (3,'promoted-replica-write')"
R "SELECT * FROM luban4426c.semi_t"
echo '===== DONE ====='
