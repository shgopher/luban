#!/bin/sh
# 18.4 生产版：MySQL 8.0.46 一主两从，复现「写完读从陈旧读」与 GTID 版本等待。
# 只创建本脚本命名的容器/网络/库表，不删任何既有东西。
set -eu
BASE=luban184
NET=${BASE}-net
M=${BASE}-mysql-master
R1=${BASE}-mysql-rep1
R2=${BASE}-mysql-rep2
PW=luban184
RPW=repl184
DB=luban184rep
P1=13316
P2=13317
P3=13318

q() { # q <容器> <库> <SQL>
  echo "SQL@$2> $3" | sed "s/$RPW/***/g"
  docker exec -i -e MYSQL_PWD=$PW "$1" mysql -uroot --batch "$2" -e "$3" 2>&1 || true
}
ready() {
  # 必须等 root 口令真正可用：mysqladmin ping 在初始化临时服务阶段就会成功。
  until docker exec -i -e MYSQL_PWD=$PW "$1" mysql -uroot -N -e 'SELECT 1' >/dev/null 2>&1; do sleep 1; done
}

echo "=== P0 环境 ==="
docker version --format 'Docker {{.Server.Version}}'
echo "mysql:8.0.46 (image digest 由本机/远程镜像决定)"

echo "=== P1 建网络与三个 MySQL 8.0.46 容器 ==="
docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
if docker ps -a --format '{{.Names}}' | grep -qx "$M"; then
  echo "复用已存在容器 ${M}/${R1}/${R2}（脚本只写自己的库表，不删任何东西）"
else
  docker run -d --name "$M" --network "$NET" -p ${P1}:3306 -e MYSQL_ROOT_PASSWORD=$PW \
    mysql:8.0.46 --server-id=1 --log-bin=mysql-bin --binlog-format=ROW \
    --gtid-mode=ON --enforce-gtid-consistency=ON >/dev/null
  docker run -d --name "$R1" --network "$NET" -p ${P2}:3306 -e MYSQL_ROOT_PASSWORD=$PW \
    mysql:8.0.46 --server-id=2 --log-bin=mysql-bin --binlog-format=ROW \
    --gtid-mode=ON --enforce-gtid-consistency=ON >/dev/null
  docker run -d --name "$R2" --network "$NET" -p ${P3}:3306 -e MYSQL_ROOT_PASSWORD=$PW \
    mysql:8.0.46 --server-id=3 --log-bin=mysql-bin --binlog-format=ROW \
    --gtid-mode=ON --enforce-gtid-consistency=ON >/dev/null
  echo "已创建 $M($P1) / $R1($P2) / $R2($P3)"
fi
ready "$M"; ready "$R1"; ready "$R2"

echo "=== P2 主库建表与初始行 ==="
q "$M" mysql "CREATE USER IF NOT EXISTS 'repl'@'%' IDENTIFIED BY '$RPW'; GRANT REPLICATION SLAVE ON *.* TO 'repl'@'%'; CREATE DATABASE IF NOT EXISTS $DB; CREATE TABLE IF NOT EXISTS $DB.users (id BIGINT PRIMARY KEY, version INT NOT NULL, nickname VARCHAR(32) NOT NULL); INSERT IGNORE INTO $DB.users VALUES (1,1,'旧昵称'); UPDATE $DB.users SET version=1,nickname='旧昵称' WHERE id=1;"
q "$M" "$DB" "SELECT 'master-init' AS src, version, nickname FROM users WHERE id=1;"

echo "=== P3 两个从库接上主库（GTID 自动定位） ==="
for c in "$R1" "$R2"; do
  q "$c" mysql "CHANGE REPLICATION SOURCE TO SOURCE_HOST='$M',SOURCE_PORT=3306,SOURCE_USER='repl',SOURCE_PASSWORD='$RPW',SOURCE_AUTO_POSITION=1,GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
done
for c in "$R1" "$R2"; do
  i=0
  until [ "$(docker exec -e MYSQL_PWD=$PW "$c" mysql -uroot -N "$DB" -e 'SELECT version FROM users WHERE id=1' 2>/dev/null)" = "1" ]; do
    i=$((i+1)); [ $i -gt 30 ] && { echo "$c 初始行未追平"; exit 1; }; sleep 1
  done
done
q "$R1" "$DB" "SELECT 'rep1-init' AS src, version, nickname FROM users WHERE id=1;"
q "$R2" "$DB" "SELECT 'rep2-init' AS src, version, nickname FROM users WHERE id=1;"

echo "=== P4 故意把 rep2 的重放线程停掉，制造复制延迟 ==="
q "$R2" mysql "STOP REPLICA SQL_THREAD;"
docker exec -i -e MYSQL_PWD=$PW "$R2" mysql -uroot --batch -e 'SHOW REPLICA STATUS\G' | grep -E 'Replica_IO_Running:|Replica_SQL_Running:|Retrieved_Gtid_Set:|Executed_Gtid_Set:'
q "$R2" mysql "SELECT @@GLOBAL.gtid_executed AS rep2_gtid_before;"

echo "=== P5 主库提交一次写，记下它的 GTID ==="
q "$M" "$DB" "UPDATE users SET version=2,nickname='新昵称' WHERE id=1;"
GTID=$(docker exec -i -e MYSQL_PWD=$PW "$M" mysql -uroot -N -e 'SELECT @@GLOBAL.gtid_executed' | tail -1)
echo "GTID@master> $GTID"
q "$R2" mysql "SELECT @@GLOBAL.gtid_executed AS rep2_gtid_after_write;"
q "$M" "$DB" "SELECT 'master-after-write' AS src, version, nickname FROM users WHERE id=1;"

echo "=== P6 写完立刻读：rep1 已追上，rep2 还是旧值 ==="
q "$R1" "$DB" "SELECT 'rep1-immediate' AS src, version, nickname FROM users WHERE id=1;"
q "$R2" "$DB" "SELECT 'rep2-immediate' AS src, version, nickname FROM users WHERE id=1;"

echo "=== P7 失败路径一：粘在落后副本上的会话仍读到旧值 ==="
q "$R2" "$DB" "SELECT 'rep2-sticky-session' AS src, version, nickname FROM users WHERE id=1;"

echo "=== P8 失败路径二：版本等待超时返回 1 ==="
q "$R2" mysql "SELECT WAIT_FOR_EXECUTED_GTID_SET('$GTID', 1) AS wait_timeout_result;"
echo "=== P9 失败路径三：非法 GTID 实参报错 ==="
q "$R2" mysql "SELECT WAIT_FOR_EXECUTED_GTID_SET('not-a-gtid', 1) AS bad_gtid;"

echo "=== P10 单调读被破坏：先读新副本，再读旧副本 ==="
q "$R1" "$DB" "SELECT 'read-1-rep1' AS src, version, nickname FROM users WHERE id=1;"
q "$R2" "$DB" "SELECT 'read-2-rep2' AS src, version, nickname FROM users WHERE id=1;"

echo "=== P11 版本等待成功与可退：恢复重放，等待 GTID 后读 ==="
q "$R2" mysql "START REPLICA SQL_THREAD;"
q "$R2" mysql "SELECT WAIT_FOR_EXECUTED_GTID_SET('$GTID', 10) AS wait_ok_result;"
q "$R2" "$DB" "SELECT 'rep2-after-wait' AS src, version, nickname FROM users WHERE id=1;"
docker exec -i -e MYSQL_PWD=$PW "$R2" mysql -uroot --batch -e 'SHOW REPLICA STATUS\G' | grep -E 'Replica_IO_Running:|Replica_SQL_Running:|Seconds_Behind_Source:'
echo "可退：q() 里把读目标从 \$M 换回 \$R1/\$R2 即关掉写后读主窗口；SQL 侧 STOP/START REPLICA 可重放这次延迟。"
