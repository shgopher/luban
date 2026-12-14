#!/bin/sh
# 18.7 生产版：MySQL 8.0.46 上把星形/链式/树形跑一遍。
# 只新建容器与目录，不删除任何东西；口令由本机环境注入，脚本从容器 Env 读取。
# 前置：docker、mysql:8.0.46 镜像；本机实测 Docker 29.9.2 / mysql:8.0.46。
set -e

NET=luban187-net
M=t187-m; A=t187-a; B=t187-b; C=t187-c; X=t187-x
PW=$(docker inspect "$M" --format '{{range .Config.Env}}{{println .}}{{end}}' | sed -n 's/^MYSQL_ROOT_PASSWORD=//p')
XP=$(docker inspect "$X" --format '{{range .Config.Env}}{{println .}}{{end}}' 2>/dev/null | sed -n 's/^MYSQL_ROOT_PASSWORD=//p' || true)

q() { docker exec -i "$1" mysql -uroot -p"$2" -e "$3" 2>/dev/null; }
pos() { q "$1" "$2" 'SHOW MASTER STATUS' | tail -1 | awk '{print $1":"$2}'; }
dumps() { q "$1" "$2" 'SHOW PROCESSLIST' | grep -c 'Binlog Dump' || true; }

echo '== 0 新建网络和四个节点（已存在就直接用） =='
docker network create "$NET" >/dev/null 2>&1 || true
i=1
for n in "$M" "$A" "$B" "$C"; do
  docker inspect "$n" >/dev/null 2>&1 || docker run -d --name "$n" --hostname "$n" --network "$NET" \
    -e MYSQL_ROOT_PASSWORD=t187pass mysql:8.0.46 \
    --server-id=$i --log-bin=/var/lib/mysql/mysql-bin --binlog-format=ROW \
    --log-replica-updates=ON --relay-log=/var/lib/mysql/relay-bin >/dev/null
  i=$((i+1))
done
PW=$(docker inspect "$M" --format '{{range .Config.Env}}{{println .}}{{end}}' | sed -n 's/^MYSQL_ROOT_PASSWORD=//p')
for n in "$M" "$A" "$B" "$C"; do
  for k in $(seq 1 30); do q "$n" "$PW" 'SELECT 1' >/dev/null 2>&1 && break; sleep 1; done
done
q "$M" "$PW" "CREATE DATABASE IF NOT EXISTS t187db; CREATE TABLE IF NOT EXISTS t187db.t(id INT PRIMARY KEY AUTO_INCREMENT, v VARCHAR(200), note VARCHAR(40))"

echo '== 1 星形：主库直发三份 =='
MP=$(pos "$M" "$PW")
for n in "$A" "$B" "$C"; do
  q "$n" "$PW" "STOP REPLICA; RESET REPLICA ALL; CHANGE REPLICATION SOURCE TO SOURCE_HOST='$M', SOURCE_USER='root', SOURCE_PASSWORD='$PW', SOURCE_LOG_FILE='${MP%%:*}', SOURCE_LOG_POS=${MP##*:}, SOURCE_DELAY=2, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
done
echo "master Binlog Dump 线程数=$(dumps "$M" "$PW")"

echo '== 2 链式：一份带宽，三跳累加 =='
for n in "$A" "$B" "$C"; do q "$n" "$PW" 'STOP REPLICA; RESET REPLICA ALL;'; done
MP=$(pos "$M" "$PW"); AP=$(pos "$A" "$PW"); BP=$(pos "$B" "$PW")
q "$A" "$PW" "CHANGE REPLICATION SOURCE TO SOURCE_HOST='$M', SOURCE_USER='root', SOURCE_PASSWORD='$PW', SOURCE_LOG_FILE='${MP%%:*}', SOURCE_LOG_POS=${MP##*:}, SOURCE_DELAY=2, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
q "$B" "$PW" "CHANGE REPLICATION SOURCE TO SOURCE_HOST='$A', SOURCE_USER='root', SOURCE_PASSWORD='$PW', SOURCE_LOG_FILE='${AP%%:*}', SOURCE_LOG_POS=${AP##*:}, SOURCE_DELAY=2, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
q "$C" "$PW" "CHANGE REPLICATION SOURCE TO SOURCE_HOST='$B', SOURCE_USER='root', SOURCE_PASSWORD='$PW', SOURCE_LOG_FILE='${BP%%:*}', SOURCE_LOG_POS=${BP##*:}, SOURCE_DELAY=2, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
echo "Binlog Dump: m=$(dumps "$M" "$PW") a=$(dumps "$A" "$PW") b=$(dumps "$B" "$PW")"

echo '== 3 树形：中继挡住扇出 =='
for n in "$A" "$B" "$C"; do q "$n" "$PW" 'STOP REPLICA; RESET REPLICA ALL;'; done
MP=$(pos "$M" "$PW"); AP=$(pos "$A" "$PW")
q "$A" "$PW" "CHANGE REPLICATION SOURCE TO SOURCE_HOST='$M', SOURCE_USER='root', SOURCE_PASSWORD='$PW', SOURCE_LOG_FILE='${MP%%:*}', SOURCE_LOG_POS=${MP##*:}, SOURCE_DELAY=2, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
q "$B" "$PW" "CHANGE REPLICATION SOURCE TO SOURCE_HOST='$M', SOURCE_USER='root', SOURCE_PASSWORD='$PW', SOURCE_LOG_FILE='${MP%%:*}', SOURCE_LOG_POS=${MP##*:}, SOURCE_DELAY=2, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
q "$C" "$PW" "CHANGE REPLICATION SOURCE TO SOURCE_HOST='$A', SOURCE_USER='root', SOURCE_PASSWORD='$PW', SOURCE_LOG_FILE='${AP%%:*}', SOURCE_LOG_POS=${AP##*:}, SOURCE_DELAY=2, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
echo "Binlog Dump: m=$(dumps "$M" "$PW") a=$(dumps "$A" "$PW") b=$(dumps "$B" "$PW")"

echo '== 4 失败路径 F1：中继停掉，下游 IO 线程报错 =='
docker stop "$A" >/dev/null
q "$C" "$PW" 'SHOW REPLICA STATUS\G' | grep -E 'Source_Host|Replica_IO_Running|Last_IO_Error' | head -3
docker start "$A" >/dev/null
q "$C" "$PW" 'STOP REPLICA; START REPLICA;'
echo "恢复后：$(q "$C" "$PW" 'SHOW REPLICA STATUS\G' | grep 'Replica_IO_Running:' | head -1)"

echo '== 5 失败路径 F2：中继 log_replica_updates=OFF，下游看不见 =='
docker stop "$B" >/dev/null 2>&1 || true
docker inspect "$X" >/dev/null 2>&1 || docker run -d --name "$X" --hostname "$X" --network "$NET" \
  -e MYSQL_ROOT_PASSWORD=t187pass mysql:8.0.46 \
  --server-id=5 --log-bin=/var/lib/mysql/mysql-bin --binlog-format=ROW \
  --log-replica-updates=OFF --relay-log=/var/lib/mysql/relay-bin >/dev/null
XP=$(docker inspect "$X" --format '{{range .Config.Env}}{{println .}}{{end}}' | sed -n 's/^MYSQL_ROOT_PASSWORD=//p')
for k in $(seq 1 30); do q "$X" "$XP" 'SELECT 1' >/dev/null 2>&1 && break; sleep 1; done
q "$M" "$PW" 'CREATE TABLE IF NOT EXISTS t187db.t2(id INT PRIMARY KEY, v VARCHAR(50))'
q "$X" "$XP" 'CREATE DATABASE IF NOT EXISTS t187db; CREATE TABLE IF NOT EXISTS t187db.t2(id INT PRIMARY KEY, v VARCHAR(50))'
q "$C" "$PW" 'CREATE DATABASE IF NOT EXISTS t187db; CREATE TABLE IF NOT EXISTS t187db.t2(id INT PRIMARY KEY, v VARCHAR(50))'
MP=$(pos "$M" "$PW"); XPOS=$(pos "$X" "$XP")
q "$X" "$XP" "STOP REPLICA; RESET REPLICA ALL; CHANGE REPLICATION SOURCE TO SOURCE_HOST='$M', SOURCE_USER='root', SOURCE_PASSWORD='$PW', SOURCE_LOG_FILE='${MP%%:*}', SOURCE_LOG_POS=${MP##*:}, SOURCE_DELAY=0, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
q "$C" "$PW" "STOP REPLICA; RESET REPLICA ALL; CHANGE REPLICATION SOURCE TO SOURCE_HOST='$X', SOURCE_USER='root', SOURCE_PASSWORD='$XP', SOURCE_LOG_FILE='${XPOS%%:*}', SOURCE_LOG_POS=${XPOS##*:}, SOURCE_DELAY=0, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
q "$M" "$PW" "INSERT INTO t187db.t2(id,v) VALUES (1,'relay-off-test')"
echo "x 变量：$(q "$X" "$XP" 'SHOW VARIABLES LIKE "log_replica_updates"' | tail -1)"
for spec in "$M:$PW" "$X:$XP" "$C:$PW"; do
  n=${spec%%:*}; p=${spec#*:}
  printf '%s t2=' "${n##*-}"; q "$n" "$p" 'SELECT COUNT(*) FROM t187db.t2' | tail -1
done

echo '== 6 可退：改回直连，从当前位点继续 =='
MP=$(pos "$M" "$PW")
q "$C" "$PW" "STOP REPLICA; RESET REPLICA ALL; CHANGE REPLICATION SOURCE TO SOURCE_HOST='$M', SOURCE_USER='root', SOURCE_PASSWORD='$PW', SOURCE_LOG_FILE='${MP%%:*}', SOURCE_LOG_POS=${MP##*:}, SOURCE_DELAY=0, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
q "$M" "$PW" "INSERT INTO t187db.t2(id,v) VALUES (2,'after-rollback')"
printf 'c t2 after rollback='; q "$C" "$PW" 'SELECT GROUP_CONCAT(v) FROM t187db.t2' | tail -1
