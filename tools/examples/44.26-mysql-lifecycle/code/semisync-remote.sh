#!/usr/bin/env bash
# 远程半同步 + 切主实验；只创建/读取/写入，不删除远程对象。
set -u
PW='Luban4426!'
export MYSQL_PWD="$PW"
SRC=luban4426-m1
REP=luban4426-rep
IMG=docker.m.daocloud.io/library/mysql:8.0.46
S() { mysql --protocol=TCP -h127.0.0.1 -P33401 -uroot -N -e "$1" 2>&1; }
R() { mysql --protocol=TCP -h127.0.0.1 -P33403 -uroot -N -e "$1" 2>&1; }
rready() {
  for i in $(seq 1 60); do
    mysql --protocol=TCP -h127.0.0.1 -P33403 -uroot -N -e 'SELECT 1' >/dev/null 2>&1 && return 0
    sleep 2
  done
  echo 'REPLICA READY TIMEOUT'; return 1
}

echo '===== S0 源库装半同步插件 ====='
S "INSTALL PLUGIN rpl_semi_sync_source SONAME 'semisync_source.so'"
S "SET GLOBAL rpl_semi_sync_source_enabled=ON"
S "SET GLOBAL rpl_semi_sync_source_timeout=3000"
S "CREATE USER IF NOT EXISTS 'repl'@'%' IDENTIFIED WITH mysql_native_password BY 'Repl4426!'"
S "GRANT REPLICATION SLAVE ON *.* TO 'repl'@'%'"
MASTER_STATUS=$(S "SHOW MASTER STATUS")
QF=$(echo "$MASTER_STATUS" | awk '{print $1}')
QPOS=$(echo "$MASTER_STATUS" | awk '{print $2}')
echo "-- SOURCE MASTER STATUS: $QF / $QPOS"
S "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status'"
S "SHOW GLOBAL VARIABLES LIKE 'rpl_semi_sync_source_timeout'"

echo '===== S1 起从库并接上半同步 ====='
docker run -d --name "$REP" --network luban4426-net -p 33403:3306 \
  -e MYSQL_ROOT_PASSWORD="$PW" "$IMG" \
  --server-id=2 --log-bin=binlog --binlog-format=ROW --binlog-row-image=FULL \
  --log-replica-updates=ON --relay-log=relaylog --innodb-buffer-pool-size=64M >/dev/null && echo REPLICA_STARTED
for i in $(seq 1 60); do
  mysql --protocol=TCP -h127.0.0.1 -P33403 -uroot -e 'SELECT 1' >/dev/null 2>&1 && break
  sleep 2
done
export MYSQL_PWD="$PW"
R() { mysql --protocol=TCP -h127.0.0.1 -P33403 -uroot -N -e "$1" 2>&1; }
R "INSTALL PLUGIN rpl_semi_sync_replica SONAME 'semisync_replica.so'"
R "SET GLOBAL rpl_semi_sync_replica_enabled=ON"
R "CHANGE REPLICATION SOURCE TO SOURCE_HOST='luban4426-m1', SOURCE_PORT=3306, SOURCE_USER='repl', SOURCE_PASSWORD='Repl4426!', SOURCE_LOG_FILE='$QF', SOURCE_LOG_POS=$QPOS"
R "START REPLICA"
R "SELECT @@rpl_semi_sync_replica_enabled, @@rpl_semi_sync_source_enabled"
sleep 3
S "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status'"
S "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_clients'"

echo '===== S2 半同步生效：insert 后 yes_tx +1，从库可见 ====='
S "CREATE TABLE IF NOT EXISTS luban4426.semi_t (id INT PRIMARY KEY, note VARCHAR(64))"
sleep 1
S "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_yes_tx'"
S "INSERT INTO luban4426.semi_t VALUES (1,'acked-by-semi-sync')"
S "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_yes_tx'"
R "SELECT * FROM luban4426.semi_t"

echo '===== S3 失败路径：停掉从库 IO 线程，主库提交卡到 timeout 后退化异步 ====='
R "STOP REPLICA IO_THREAD"
echo '-- 主库执行 insert（超时 3000ms 后降级异步） --'
/usr/bin/time -f 'elapsed=%e s' mysql --protocol=TCP -h127.0.0.1 -P33401 -uroot -N -e "INSERT INTO luban4426.semi_t VALUES (2,'degraded-to-async')" 2>&1
S "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status'"
S "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_no_tx'"
R "SELECT * FROM luban4426.semi_t"

echo '===== S4 恢复：从库 IO 线程起来后追上，半同步重新 ON ====='
R "START REPLICA IO_THREAD"
sleep 3
R "SELECT * FROM luban4426.semi_t"
S "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_status'"
S "SHOW GLOBAL STATUS LIKE 'Rpl_semi_sync_source_clients'"

echo '===== S5 切主：停主库（不删除容器），从库已持全部已确认事务 ====='
docker stop luban4426-m1 >/dev/null && echo SOURCE_STOPPED
R "STOP REPLICA"
R "SELECT @@read_only, @@super_read_only"
R "SELECT * FROM luban4426.semi_t"
R "SHOW MASTER STATUS"
R "SET GLOBAL super_read_only=OFF"
R "INSERT INTO luban4426.semi_t VALUES (3,'promoted-replica-write')"
R "SELECT * FROM luban4426.semi_t"
echo '===== DONE: 半同步实验结束，源容器只是 stop，未删除 ====='
