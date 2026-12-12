#!/bin/bash
# 在主库建 Memory / InnoDB 对照表并配好复制；从 binlog.000003 的 157 位点重放。
# 用法：MYSQL4429_PW='测试密码' bash remote-setup.sh
set -u
PW="${MYSQL4429_PW:?set MYSQL4429_PW}"
M="docker exec -i luban4429-master mysql -uroot -p$PW"
S="docker exec -i luban4429-slave mysql -uroot -p$PW"

$M -e "CREATE DATABASE IF NOT EXISTS d4429; CREATE USER IF NOT EXISTS 'repl4429'@'%' IDENTIFIED WITH mysql_native_password BY 'Repl4429!'; GRANT REPLICATION SLAVE ON *.* TO 'repl4429'@'%'; FLUSH PRIVILEGES;"
$M -e "CREATE TABLE IF NOT EXISTS d4429.t_mem_repl(id int primary key, c int) ENGINE=MEMORY; INSERT INTO d4429.t_mem_repl VALUES (1,1),(2,2),(3,3); CREATE TABLE IF NOT EXISTS d4429.t_inn_repl(id int primary key, c int) ENGINE=InnoDB; INSERT INTO d4429.t_inn_repl VALUES (1,1),(2,2),(3,3);"
$S -e "CHANGE MASTER TO MASTER_HOST='luban4429-master', MASTER_USER='repl4429', MASTER_PASSWORD='Repl4429!', MASTER_LOG_FILE='binlog.000003', MASTER_LOG_POS=157, GET_MASTER_PUBLIC_KEY=1; START SLAVE;"
for i in $(seq 1 30); do
  BEHIND=$($S -N -e "SHOW SLAVE STATUS\G" | awk '/Seconds_Behind_Master:/{print $2}' | head -1)
  [ "$BEHIND" = "0" ] && { echo "REPLICA_SYNCED after ${i}s"; break; }
  sleep 2
done
printf 'master mem: '; $M -N -e "SELECT COUNT(*) FROM d4429.t_mem_repl;" 2>/dev/null
printf 'slave  mem: '; $S -N -e "SELECT COUNT(*) FROM d4429.t_mem_repl;" 2>/dev/null
