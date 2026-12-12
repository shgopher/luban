#!/usr/bin/env bash
# 44.13 生产版实验：在远程 Ubuntu 24.04 + MySQL 8.0.46 上真跑一主一从。
# 只创建 / 读取 / 写入，不删除任何远程对象；重跑请换容器名，不要 docker rm。
set -u

SRC=${SRC:-luban4413-src2}
REP=${REP:-luban4413-rep3}
SINGLE=${SINGLE:-luban4413-single}
ROOTPW=${ROOTPW:-Root_4413}

srcsql() { docker exec "$SRC" mysql -uroot -p"$ROOTPW" -e "$1" 2>/dev/null; }
repsql() { docker exec "$REP" mysql -uroot -p"$ROOTPW" -e "$1" 2>/dev/null; }
singlesql() { docker exec "$SINGLE" mysql -uroot -p"$ROOTPW" -e "$1" 2>/dev/null; }
# GTID 集合可能跨多行（切换后会有两个 server_uuid），先把换行去掉再传给等待函数。
srcgtid() { srcsql 'SELECT REPLACE(@@GLOBAL.gtid_executed, CHAR(10), "")' | tail -1; }
repgtid() { repsql 'SELECT REPLACE(@@GLOBAL.gtid_executed, CHAR(10), "")' | tail -1; }
repstatus() { repsql 'SHOW REPLICA STATUS\G' | grep -E 'Source_Host|Replica_IO_Running|Replica_SQL_Running|Seconds_Behind_Source|Last_IO_Error:|Last_SQL_Error:|Retrieved_Gtid_Set|Executed_Gtid_Set|Auto_Position'; }
hr() { echo; echo "==================== $* ===================="; }

hr E0 环境
srcsql 'SELECT @@version AS ver, @@server_id AS id, @@gtid_mode AS gtid, @@binlog_format AS fmt, @@sync_binlog AS sync_binlog, @@innodb_flush_log_at_trx_commit AS flush_log, @@rpl_semi_sync_source_enabled AS semi_enabled, @@rpl_semi_sync_source_wait_point AS wait_point, @@rpl_semi_sync_source_timeout AS timeout_ms;'
repsql 'SELECT @@version AS ver, @@server_id AS id, @@gtid_mode AS gtid, @@read_only AS ro, @@super_read_only AS sro, @@replica_parallel_workers AS workers, @@rpl_semi_sync_replica_enabled AS semi_enabled;'
repstatus

hr E1 基线复制：写入主库，按 GTID 等从库追平
srcsql "INSERT INTO luban4413.orders(note) VALUES ('baseline-1'),('baseline-2');"
G1=$(srcgtid)
echo "source gtid_executed = $G1"
echo -n "replica WAIT_FOR_EXECUTED_GTID_SET = "
repsql "SELECT WAIT_FOR_EXECUTED_GTID_SET('$G1', 5);" | tail -1
echo '-- source --'
srcsql 'SELECT id, note FROM luban4413.orders ORDER BY id;'
echo '-- replica --'
repsql 'SELECT id, note FROM luban4413.orders ORDER BY id;'

hr E2 过期读：停掉 IO 线程，主库已提交但从库没收到
repsql 'STOP REPLICA IO_THREAD;'
sleep 1
srcsql "INSERT INTO luban4413.orders(note) VALUES ('io-stopped');"
G2=$(srcgtid)
echo "source gtid_executed = $G2"
echo '-- replica status while IO thread is stopped --'
repstatus
echo -n 'replica rows = '
repsql 'SELECT COUNT(*) FROM luban4413.orders;' | tail -1
echo -n "WAIT_FOR_EXECUTED_GTID_SET(gtid,1) before restart = "
repsql "SELECT WAIT_FOR_EXECUTED_GTID_SET('$G2', 1);" | tail -1
repsql 'START REPLICA IO_THREAD;'
echo -n "WAIT_FOR_EXECUTED_GTID_SET(gtid,5) after restart = "
repsql "SELECT WAIT_FOR_EXECUTED_GTID_SET('$G2', 5);" | tail -1
repsql 'SELECT id, note FROM luban4413.orders ORDER BY id;'

hr E3 半同步：ACK 与超时退化
srcsql 'SET GLOBAL rpl_semi_sync_source_enabled = ON; SET GLOBAL rpl_semi_sync_source_timeout = 1000;'
repsql 'SET GLOBAL rpl_semi_sync_replica_enabled = ON;'
# 从库插件的 ACK 能力在 IO thread 建连时协商，打开开关后要重启 IO thread 才会注册成 semi-sync client。
repsql 'STOP REPLICA IO_THREAD; START REPLICA IO_THREAD;'
sleep 1
srcsql 'SHOW STATUS LIKE "Rpl_semi_sync_source_status"; SHOW STATUS LIKE "Rpl_semi_sync_source_clients"; SHOW STATUS LIKE "Rpl_semi_sync_source_yes_tx"; SHOW STATUS LIKE "Rpl_semi_sync_source_no_tx";'
srcsql "INSERT INTO luban4413.orders(note) VALUES ('semi-sync-ack');"
echo '-- after one write with ACK --'
srcsql 'SHOW STATUS LIKE "Rpl_semi_sync_source_yes_tx"; SHOW STATUS LIKE "Rpl_semi_sync_source_no_tx";'
echo '-- stop replica IO thread, then one write --'
repsql 'STOP REPLICA IO_THREAD;'
sleep 1
T0=$(python3 -c 'import time; print(int(time.time()*1000))')
docker exec "$SRC" mysql -uroot -p"$ROOTPW" -e "INSERT INTO luban4413.orders(note) VALUES ('semi-timeout');" 2>&1 || true
T1=$(python3 -c 'import time; print(int(time.time()*1000))')
echo "elapsed_ms=$((T1-T0))"
srcsql 'SHOW STATUS LIKE "Rpl_semi_sync_source_status"; SHOW STATUS LIKE "Rpl_semi_sync_source_clients"; SHOW STATUS LIKE "Rpl_semi_sync_source_yes_tx"; SHOW STATUS LIKE "Rpl_semi_sync_source_no_tx";'
repsql 'START REPLICA IO_THREAD;'

hr E4 只读失败路径：普通账号与 SUPER 都写不进从库
echo '-- app user on replica --'
docker exec -i "$REP" mysql -uapp -pApp_4413 -h127.0.0.1 -e "INSERT INTO luban4413.orders(note) VALUES ('app-write');" 2>&1 || true
echo '-- root / SUPER on replica (super_read_only=ON) --'
docker exec "$REP" mysql -uroot -p"$ROOTPW" -e "INSERT INTO luban4413.orders(note) VALUES ('root-write');" 2>&1 || true

hr E5 切换与回滚：提升从库、旧主接回、恢复原角色
G3=$(srcgtid)
echo -n "replica caught up, WAIT = "
repsql "SELECT WAIT_FOR_EXECUTED_GTID_SET('$G3', 5);" | tail -1
echo '-- fence old source, promote replica --'
srcsql 'SET GLOBAL super_read_only = ON; SET GLOBAL read_only = ON;'
repsql 'SET GLOBAL super_read_only = OFF; SET GLOBAL read_only = OFF;'
repsql "INSERT INTO luban4413.orders(note) VALUES ('promoted-write');"
echo '-- new primary (replica) newest rows --'
repsql 'SELECT id, note FROM luban4413.orders ORDER BY id DESC LIMIT 3;'
echo '-- old source still missing the promoted write --'
srcsql 'SELECT id, note FROM luban4413.orders ORDER BY id DESC LIMIT 3;'
echo '-- attach old source back to new primary by GTID --'
srcsql "CHANGE REPLICATION SOURCE TO SOURCE_HOST='$REP', SOURCE_PORT=3306, SOURCE_USER='repl', SOURCE_PASSWORD='Repl_4413', SOURCE_AUTO_POSITION=1, GET_SOURCE_PUBLIC_KEY=1;"
srcsql 'START REPLICA;'
G4=$(repgtid)
echo -n "old source WAIT after attach = "
srcsql "SELECT WAIT_FOR_EXECUTED_GTID_SET('$G4', 5);" | tail -1
echo '-- old source caught up --'
srcsql 'SELECT id, note FROM luban4413.orders ORDER BY id DESC LIMIT 3;'
echo '-- restore original roles --'
srcsql 'STOP REPLICA; SET GLOBAL read_only = OFF; SET GLOBAL super_read_only = OFF;'
repsql "CHANGE REPLICATION SOURCE TO SOURCE_HOST='$SRC', SOURCE_PORT=3306, SOURCE_USER='repl', SOURCE_PASSWORD='Repl_4413', SOURCE_AUTO_POSITION=1, GET_SOURCE_PUBLIC_KEY=1;"
repsql 'START REPLICA;'
repsql 'SET GLOBAL read_only = ON; SET GLOBAL super_read_only = ON;'
repstatus

hr E6 GTID 关闭下的两个函数
singlesql 'SELECT @@gtid_mode AS gtid_mode, @@log_bin AS log_bin;'
docker exec "$SINGLE" mysql -uroot -p"$ROOTPW" -e "SELECT WAIT_FOR_EXECUTED_GTID_SET('3E11FA47-71CA-11E1-9E33-C80AA9429562:101', 1);" 2>&1 || true
FILEPOS=$(singlesql 'SHOW MASTER STATUS' | tail -1)
echo "SHOW MASTER STATUS = $FILEPOS"
FILE=$(echo "$FILEPOS" | awk '{print $1}')
POS=$(echo "$FILEPOS" | awk '{print $2}')
docker exec "$SINGLE" mysql -uroot -p"$ROOTPW" -e "SELECT MASTER_POS_WAIT('$FILE', $POS, 1);" 2>&1 || true

echo
echo '=== ALL EXPERIMENTS FINISHED ==='
