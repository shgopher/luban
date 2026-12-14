#!/usr/bin/env bash
# 17.4 生产版：MySQL 8.0.46 一主一从，实测「写等远端确认」与「写不等」。
# 只创建容器、网络、库表；不 DROP 表、不删容器、不删镜像。重跑请换新的 id。
set -e
P='Luban174Root'
R='Luban174Repl'
SM() { local c="$1"; shift; docker exec "$c" mysql -uroot -p"$P" --batch --skip-column-names --default-character-set=utf8mb4 "$@" 2>/dev/null; }
Q()  { SM "$1" -e "$2"; }
rows(){ Q "$1" "SELECT GROUP_CONCAT(CONCAT(id,'=',val) ORDER BY id) FROM luban174.orders" || true; }
have(){ Q "$1" "SELECT COUNT(*) FROM luban174.orders WHERE id=1 AND val='v1'" 2>/dev/null || echo 0; }

echo '######## 0. 环境与拓扑 ########'
docker version --format 'client={{.Client.Version}} server={{.Server.Version}}'
Q luban174-src 'SELECT VERSION()' 2>/dev/null || true
docker network create luban174-net >/dev/null 2>&1 || true
for spec in 'luban174-src 1' 'luban174-rep 2'; do
  set -- $spec; name=$1; sid=$2
  if [ -z "$(docker ps -a --format '{{.Names}}' | grep -x "$name")" ]; then
    docker run -d --name "$name" --network luban174-net \
      -e MYSQL_ROOT_PASSWORD="$P" mysql:8.0.46 \
      --server-id="$sid" --log-bin=mysql-bin --binlog-format=ROW \
      --gtid-mode=ON --enforce-gtid-consistency=ON --host-cache-size=0 >/dev/null
    echo "created $name"
  fi
done
for name in luban174-src luban174-rep; do
  n=0; until Q "$name" 'SELECT 1' >/dev/null 2>&1; do n=$((n+1)); [ $n -gt 60 ] && exit 1; sleep 1; done
done
echo 'ready'
Q luban174-src 'SELECT VERSION()'

echo '######## 1. 搭复制链路 ########'
Q luban174-src "INSTALL PLUGIN rpl_semi_sync_source SONAME 'semisync_source.so'" || true
Q luban174-rep "INSTALL PLUGIN rpl_semi_sync_replica SONAME 'semisync_replica.so'" || true
Q luban174-rep 'SET GLOBAL rpl_semi_sync_replica_enabled=ON'
Q luban174-src "CREATE USER IF NOT EXISTS 'repl'@'%' IDENTIFIED BY '$R'; GRANT REPLICATION SLAVE ON *.* TO 'repl'@'%'; FLUSH PRIVILEGES;"
Q luban174-rep "CHANGE REPLICATION SOURCE TO SOURCE_HOST='luban174-src', SOURCE_USER='repl', SOURCE_PASSWORD='$R', SOURCE_AUTO_POSITION=1, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;" || true
Q luban174-src "CREATE DATABASE IF NOT EXISTS luban174; CREATE TABLE IF NOT EXISTS luban174.orders (id INT PRIMARY KEY, val VARCHAR(20)); INSERT INTO luban174.orders VALUES (1,'v1') ON DUPLICATE KEY UPDATE val='v1';"
n=0; until [ "$(have luban174-rep)" = '1' ]; do n=$((n+1)); [ $n -gt 30 ] && exit 1; sleep 1; done
echo -n 'src: '; rows luban174-src; echo -n 'rep: '; rows luban174-rep

echo '######## 2. EC：写等一个远端确认（半同步 ON） ########'
Q luban174-src "SET GLOBAL rpl_semi_sync_source_enabled=ON; SET GLOBAL rpl_semi_sync_source_wait_point='AFTER_SYNC'; SET GLOBAL rpl_semi_sync_source_timeout=10000; SET GLOBAL rpl_semi_sync_source_wait_for_replica_count=1"
YES0=$(Q luban174-src "SHOW STATUS LIKE 'Rpl_semi_sync_source_yes_tx'" | awk '{print $2}')
Q luban174-src "SET @t0=SYSDATE(6); INSERT INTO luban174.orders VALUES (2,'v2a') ON DUPLICATE KEY UPDATE val='v2a'; SELECT CONCAT('insert_ms=',ROUND(TIMESTAMPDIFF(MICROSECOND,@t0,SYSDATE(6))/1000,2))"
YES1=$(Q luban174-src "SHOW STATUS LIKE 'Rpl_semi_sync_source_yes_tx'" | awk '{print $2}')
echo "yes_tx: ${YES0} → ${YES1}"
sleep 1; echo -n 'src: '; rows luban174-src; echo -n 'rep: '; rows luban174-rep

echo '######## 3. EL：写不等远端 + 从库 SQL 线程停 → 陈旧读 ########'
Q luban174-src 'SET GLOBAL rpl_semi_sync_source_enabled=OFF'
Q luban174-rep 'STOP REPLICA SQL_THREAD;'
Q luban174-src "SET @t0=SYSDATE(6); INSERT INTO luban174.orders VALUES (3,'v3a') ON DUPLICATE KEY UPDATE val='v3a'; SELECT CONCAT('insert_ms=',ROUND(TIMESTAMPDIFF(MICROSECOND,@t0,SYSDATE(6))/1000,2))"
echo -n 'src: '; rows luban174-src; echo -n 'rep(SQL 停): '; rows luban174-rep
Q luban174-rep 'START REPLICA SQL_THREAD;'; sleep 1; echo -n 'rep(SQL 开): '; rows luban174-rep

echo '######## 4. P 分支选可用：远端 IO 停 + 1 秒超时后照样返回 ########'
Q luban174-src "SET GLOBAL rpl_semi_sync_source_enabled=ON; SET GLOBAL rpl_semi_sync_source_timeout=1000"
Q luban174-rep 'STOP REPLICA IO_THREAD;'
NO0=$(Q luban174-src "SHOW STATUS LIKE 'Rpl_semi_sync_source_no_times'" | awk '{print $2}')
Q luban174-src "SET @t0=SYSDATE(6); INSERT INTO luban174.orders VALUES (4,'v4a') ON DUPLICATE KEY UPDATE val='v4a'; SELECT CONCAT('insert_ms=',ROUND(TIMESTAMPDIFF(MICROSECOND,@t0,SYSDATE(6))/1000,2))"
NO1=$(Q luban174-src "SHOW STATUS LIKE 'Rpl_semi_sync_source_no_times'" | awk '{print $2}')
echo "no_times: ${NO0} → ${NO1}"
Q luban174-src "SHOW STATUS LIKE 'Rpl_semi_sync_source_status'"
echo -n 'src: '; rows luban174-src; echo -n 'rep(IO 停): '; rows luban174-rep
Q luban174-rep 'START REPLICA IO_THREAD;'; sleep 2
Q luban174-src "SHOW STATUS LIKE 'Rpl_semi_sync_source_status'"
Q luban174-src "SET @t0=SYSDATE(6); INSERT INTO luban174.orders VALUES (5,'v5a') ON DUPLICATE KEY UPDATE val='v5a'; SELECT CONCAT('recover_insert_ms=',ROUND(TIMESTAMPDIFF(MICROSECOND,@t0,SYSDATE(6))/1000,2))"
Q luban174-src "SHOW STATUS LIKE 'Rpl_semi_sync_source_status'"
sleep 1; echo -n 'rep(IO 开): '; rows luban174-rep

echo '######## 5. 可退：参数调回、复制恢复 ########'
Q luban174-src "SET GLOBAL rpl_semi_sync_source_enabled=OFF; SET GLOBAL rpl_semi_sync_source_timeout=10000; SET GLOBAL rpl_semi_sync_source_wait_for_replica_count=1; SET GLOBAL rpl_semi_sync_source_wait_point='AFTER_SYNC'"
Q luban174-src 'SHOW GLOBAL VARIABLES LIKE "rpl_semi_sync_source_enabled"'
Q luban174-src 'SHOW GLOBAL VARIABLES LIKE "rpl_semi_sync_source_timeout"'
Q luban174-rep 'SHOW REPLICA STATUS\G' | grep -E 'Replica_IO_Running|Replica_SQL_Running' || true
echo -n 'src: '; rows luban174-src; echo -n 'rep: '; rows luban174-rep
