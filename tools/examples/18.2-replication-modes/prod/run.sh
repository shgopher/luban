#!/usr/bin/env bash
# 18.2 生产版：MySQL 8.0.46 半同步实测。
# 只创建容器、网络、库表；不 DROP 表、不删容器、不删镜像。重跑请换新的 id。
set -e
P='LubanDemo182'
R='LubanRepl182'
SM() { local c="$1"; shift; docker exec "$c" mysql -uroot -p"$P" --batch --skip-column-names --default-character-set=utf8mb4 "$@" 2>/dev/null; }
Q()  { SM "$1" -e "$2"; }
rows(){ Q "$1" "SELECT GROUP_CONCAT(CONCAT(id,'=',status) ORDER BY id) FROM luban182.orders"; }
now(){ date +%s%3N; }

echo '######## 1. 建一主两从 ########'
docker network create luban182-net >/dev/null 2>&1 || true
for spec in 'luban182-src 1' 'luban182-rep1 2' 'luban182-rep2 3'; do
  set -- $spec; name=$1; sid=$2
  if [ -z "$(docker ps -a --format '{{.Names}}' | grep -x "$name")" ]; then
    docker run -d --name "$name" --network luban182-net \
      -e MYSQL_ROOT_PASSWORD="$P" mysql:8.0.46 \
      --server-id="$sid" --log-bin=mysql-bin --binlog-format=ROW \
      --gtid-mode=ON --enforce-gtid-consistency=ON --host-cache-size=0 >/dev/null
    echo "created $name"
  fi
done
for name in luban182-src luban182-rep1 luban182-rep2; do
  n=0; until Q "$name" 'SELECT 1' >/dev/null 2>&1; do n=$((n+1)); [ $n -gt 60 ] && exit 1; sleep 1; done
done
echo 'ready'

echo '######## 2. 插件与复制链路 ########'
Q luban182-src "INSTALL PLUGIN rpl_semi_sync_source SONAME 'semisync_source.so'"
for r in luban182-rep1 luban182-rep2; do Q "$r" "INSTALL PLUGIN rpl_semi_sync_replica SONAME 'semisync_replica.so'"; done
Q luban182-src "CREATE USER IF NOT EXISTS 'repl'@'%' IDENTIFIED BY '$R'; GRANT REPLICATION SLAVE ON *.* TO 'repl'@'%'; FLUSH PRIVILEGES;"
for r in luban182-rep1 luban182-rep2; do
  Q "$r" "CHANGE REPLICATION SOURCE TO SOURCE_HOST='luban182-src', SOURCE_USER='repl', SOURCE_PASSWORD='$R', SOURCE_AUTO_POSITION=1, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
done
Q luban182-src "CREATE DATABASE IF NOT EXISTS luban182; CREATE TABLE IF NOT EXISTS luban182.orders (id INT PRIMARY KEY, status VARCHAR(20)); INSERT INTO luban182.orders VALUES (1,'NEW') ON DUPLICATE KEY UPDATE status='NEW';"
sleep 1
for n in luban182-src luban182-rep1 luban182-rep2; do echo -n "$n: "; rows "$n"; done

echo '######## 3. 异步：插件关 + 从库 IO 停，写立即返回 ########'
Q luban182-src 'SET GLOBAL rpl_semi_sync_source_enabled=OFF'
for r in luban182-rep1 luban182-rep2; do Q "$r" 'STOP REPLICA IO_THREAD;'; done
Q luban182-src "SET @t0=SYSDATE(6); INSERT INTO luban182.orders VALUES (2,'ASYNC'); SELECT CONCAT('insert_ms=',ROUND(TIMESTAMPDIFF(MICROSECOND,@t0,SYSDATE(6))/1000,2))"
echo -n 'src: '; rows luban182-src; echo -n 'rep1: '; rows luban182-rep1
for r in luban182-rep1 luban182-rep2; do Q "$r" 'START REPLICA IO_THREAD;'; done
sleep 1; echo -n 'rep1 恢复 1 秒后: '; rows luban182-rep1

echo '######## 4. 半同步正常 + 收到≠回放 ########'
Q luban182-src "SET GLOBAL rpl_semi_sync_source_enabled=ON; SET GLOBAL rpl_semi_sync_source_wait_point='AFTER_SYNC'; SET GLOBAL rpl_semi_sync_source_timeout=1000; SET GLOBAL rpl_semi_sync_source_wait_for_replica_count=1"
sleep 1
Q luban182-src "SET @t0=SYSDATE(6); INSERT INTO luban182.orders VALUES (3,'SEMI'); SELECT CONCAT('insert_ms=',ROUND(TIMESTAMPDIFF(MICROSECOND,@t0,SYSDATE(6))/1000,2))"
Q luban182-src "SHOW STATUS LIKE 'Rpl_semi_sync_source_yes_tx'"
Q luban182-rep1 'STOP REPLICA SQL_THREAD;'
Q luban182-src "INSERT INTO luban182.orders VALUES (4,'RECV')"
echo -n 'src: '; rows luban182-src; echo -n 'rep1(SQL 停): '; rows luban182-rep1; echo -n 'rep2: '; rows luban182-rep2
Q luban182-rep1 'START REPLICA SQL_THREAD;'; sleep 1; echo -n 'rep1(SQL 开): '; rows luban182-rep1

echo '######## 5. 超时退化：从库全停，1 秒后照样返回 ########'
for r in luban182-rep1 luban182-rep2; do Q "$r" 'STOP REPLICA IO_THREAD;'; done
Q luban182-src "SET @t0=SYSDATE(6); INSERT INTO luban182.orders VALUES (5,'DEGRADED'); SELECT CONCAT('insert_ms=',ROUND(TIMESTAMPDIFF(MICROSECOND,@t0,SYSDATE(6))/1000,2))"
Q luban182-src "SHOW STATUS LIKE 'Rpl_semi_sync_source_no_times'"; Q luban182-src "SHOW STATUS LIKE 'Rpl_semi_sync_source_status'"
for r in luban182-rep1 luban182-rep2; do Q "$r" 'START REPLICA IO_THREAD;'; done
sleep 1; Q luban182-src "SHOW STATUS LIKE 'Rpl_semi_sync_source_status'"

echo '######## 6. 等齐全部副本与可退 ########'
Q luban182-src 'SET GLOBAL rpl_semi_sync_source_wait_for_replica_count=2'
Q luban182-src "INSERT INTO luban182.orders VALUES (6,'WAIT2')"
Q luban182-rep1 'STOP REPLICA IO_THREAD;'
Q luban182-src "INSERT INTO luban182.orders VALUES (7,'WAIT2_TIMEOUT')"
Q luban182-rep1 'START REPLICA IO_THREAD;'
Q luban182-src "SET GLOBAL rpl_semi_sync_source_wait_for_replica_count=1; SET GLOBAL rpl_semi_sync_source_timeout=10000; SET GLOBAL rpl_semi_sync_source_wait_point='AFTER_SYNC'; SET GLOBAL rpl_semi_sync_source_enabled=OFF"
sleep 1
for n in luban182-src luban182-rep1 luban182-rep2; do echo -n "$n: "; rows "$n"; done
