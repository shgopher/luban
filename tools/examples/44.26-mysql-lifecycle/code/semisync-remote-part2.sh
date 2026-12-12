#!/usr/bin/env bash
# 半同步实验续跑：把库/表建在复制启动之后，确保从库能收到；不删除远程对象。
set -u
export MYSQL_PWD='Luban4426!'
SRC=luban4426-m1
Q() { mysql --protocol=TCP -h127.0.0.1 -P33401 -uroot -N -e "$1" 2>&1; }
R() { mysql --protocol=TCP -h127.0.0.1 -P33403 -uroot -N -e "$1" 2>&1; }
ready1() { for i in $(seq 1 60); do Q 'SELECT 1' >/dev/null 2>&1 && return 0; sleep 2; done; echo SRC_TIMEOUT; }
ready3() { for i in $(seq 1 60); do R 'SELECT 1' >/dev/null 2>&1 && return 0; sleep 2; done; echo REP_TIMEOUT; }

echo '===== P1 重新启动源库 + 复制线程 ====='
docker start "$SRC" >/dev/null && echo SOURCE_STARTED
ready1
R "START REPLICA"
sleep 2
Q "SHOW MASTER STATUS"
R "SHOW REPLICA STATUS\G" | grep -E 'Source_Host|Replica_IO_Running|Replica_SQL_Running|Seconds_Behind_Source|Last_Replica_Error' || true

echo '===== P2 在复制已启动后建库建表 ====='
Q "CREATE DATABASE IF NOT EXISTS luban4426b"
Q "CREATE TABLE IF NOT EXISTS luban4426b.semi_t (id INT PRIMARY KEY, note VARCHAR(64))"
sleep 2
R "SHOW DATABASES LIKE 'luban4426b'"
R "SELECT * FROM luban4426b.semi_t"
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status'"
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_clients'"

echo '===== P3 半同步确认：yes_tx 增长 + 从库可见 ====='
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_yes_tx'"
Q "INSERT INTO luban4426b.semi_t VALUES (1,'acked-by-semi-sync')"
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_yes_tx'"
R "SELECT * FROM luban4426b.semi_t"

echo '===== P4 失败路径：停从库 IO 线程，主库 3 秒后退化异步 ====='
R "STOP REPLICA IO_THREAD"
/usr/bin/time -f 'elapsed=%e s' mysql --protocol=TCP -h127.0.0.1 -P33401 -uroot -N -e "INSERT INTO luban4426b.semi_t VALUES (2,'degraded-to-async')" 2>&1
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status'"
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_no_tx'"
R "SELECT * FROM luban4426b.semi_t"

echo '===== P5 恢复 IO 线程，追平后半同步重新 ON ====='
R "START REPLICA IO_THREAD"
sleep 3
R "SELECT * FROM luban4426b.semi_t"
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status'"
Q "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_clients'"

echo '===== P6 切主：停源库（不删除），从库持全部已确认事务并可读可写 ====='
docker stop "$SRC" >/dev/null && echo SOURCE_STOPPED
R "STOP REPLICA"
R "SELECT * FROM luban4426b.semi_t"
R "SHOW MASTER STATUS"
R "SET GLOBAL super_read_only=OFF"
R "INSERT INTO luban4426b.semi_t VALUES (3,'promoted-replica-write')"
R "SELECT * FROM luban4426b.semi_t"
echo '===== DONE ====='
