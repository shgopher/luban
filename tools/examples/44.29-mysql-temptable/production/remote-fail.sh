#!/bin/bash
# 只重启备库容器（不删除）；随后主库发一条 ROW 格式 UPDATE，观察 1032。
# 用法：MYSQL4429_PW='测试密码' bash remote-fail.sh
set -u
PW="${MYSQL4429_PW:?set MYSQL4429_PW}"
M="docker exec -i luban4429-master mysql -uroot -p$PW"
S="docker exec -i luban4429-slave mysql -uroot -p$PW"

docker restart luban4429-slave
for i in $(seq 1 60); do
  OK=$(docker exec luban4429-slave mysqladmin -uroot -p"$PW" ping 2>/dev/null | tail -1)
  [ "$OK" = "mysqld is alive" ] && { echo "SLAVE_ALIVE after ${i}s"; break; }
  sleep 2
done
printf 'master mem rows: '; $M -N -e "SELECT COUNT(*) FROM d4429.t_mem_repl;" 2>/dev/null
printf 'slave  mem rows: '; $S -N -e "SELECT COUNT(*) FROM d4429.t_mem_repl;" 2>/dev/null
printf 'slave  inn rows: '; $S -N -e "SELECT COUNT(*) FROM d4429.t_inn_repl;" 2>/dev/null
$S -e "SHOW BINLOG EVENTS;" 2>/dev/null | grep -i 'in-memory' || true
$M -e "SET SESSION binlog_format=ROW; UPDATE d4429.t_mem_repl SET c=8 WHERE id=3;" 2>/dev/null
$S -e "SET GLOBAL binlog_format=ROW; START SLAVE;" 2>/dev/null
sleep 5
$S -e "SHOW SLAVE STATUS\G" 2>/dev/null | grep -E 'Slave_SQL_Running|Last_SQL_Errno|Last_SQL_Error'
$S -e "SELECT LAST_ERROR_NUMBER, LAST_ERROR_MESSAGE FROM performance_schema.replication_applier_status_by_worker WHERE LAST_ERROR_NUMBER<>0\G" 2>/dev/null
