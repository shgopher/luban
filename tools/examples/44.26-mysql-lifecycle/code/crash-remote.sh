#!/usr/bin/env bash
# 在远程 189.24.91.75 上运行（容器 luban4426-m1 已启动）。
# 只创建/读取/写入，不删除远程任何对象；kill -9 指 SIGKILL mysqld 进程，容器 restart 不删除。
set -u
PW='Luban4426!'
export MYSQL_PWD="$PW"
CN=luban4426-m1
Q() { mysql --protocol=TCP -h127.0.0.1 -P33401 -uroot -N -e "$1" 2>&1; }
ready() {
  for i in $(seq 1 60); do
    mysql --protocol=TCP -h127.0.0.1 -P33401 -uroot -N -e 'SELECT 1' >/dev/null 2>&1 && return 0
    sleep 2
  done
  echo 'READY TIMEOUT'; return 1
}

echo '===== A0 环境与前置 ====='
Q "SELECT VERSION(), @@log_bin, @@binlog_format, @@sync_binlog, @@innodb_flush_log_at_trx_commit, @@innodb_redo_log_capacity"
Q "CREATE DATABASE IF NOT EXISTS luban4426"
Q "CREATE TABLE IF NOT EXISTS luban4426.t (id INT PRIMARY KEY, c INT)"
Q "INSERT INTO luban4426.t VALUES (2,0) ON DUPLICATE KEY UPDATE c=0"
Q "SELECT * FROM luban4426.t"
Q "SHOW MASTER STATUS"

echo '===== A1 已提交事务：kill -9 后仍在，binlog 有 Xid ====='
Q "UPDATE luban4426.t SET c=1 WHERE id=2"
Q "SELECT c FROM luban4426.t WHERE id=2"
echo '-- kill -9 mysqld --'
docker kill -s KILL "$CN" >/dev/null
docker start "$CN" >/dev/null
ready
Q "SELECT c FROM luban4426.t WHERE id=2"
Q "SHOW BINLOG EVENTS IN 'binlog.000003'"

echo '===== A2 未提交事务：kill -9 后回滚，binlog 无该事务 ====='
echo '-- 后台连接：begin; update c=99; sleep 20; commit --'
( Q "BEGIN; UPDATE luban4426.t SET c=99 WHERE id=2; SELECT SLEEP(20); COMMIT;" >/tmp/luban4426-inflight.txt 2>&1 & )
sleep 4
echo '-- 在 sleep 期间 kill -9 mysqld --'
docker kill -s KILL "$CN" >/dev/null
docker start "$CN" >/dev/null
sleep 2
echo '-- 后台连接回显 --'
cat /tmp/luban4426-inflight.txt 2>/dev/null || true
ready
Q "SELECT c FROM luban4426.t WHERE id=2"
Q "SHOW BINLOG EVENTS IN 'binlog.000003'"

echo '===== A3 =0 时 LSN 分层（进程崩溃不丢 page cache，掉电才丢） ====='
Q "SET GLOBAL innodb_flush_log_at_trx_commit=0"
Q "CREATE TABLE IF NOT EXISTS luban4426.big2 (id INT PRIMARY KEY, c INT)"
Q "INSERT INTO luban4426.big2 WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<5000) SELECT n, 0 FROM seq"
Q "UPDATE luban4426.big2 SET c=c+1 WHERE id<=5000"
docker exec "$CN" sh -c 'MYSQL_PWD="'"$PW"'" mysql -uroot -e "SHOW ENGINE INNODB STATUS\G" 2>/dev/null' | grep -E 'Log sequence number|Log flushed up to|Pages flushed up to|Last checkpoint at|Modified db pages' || true
Q "SET GLOBAL innodb_flush_log_at_trx_commit=1"

echo '===== DONE: kill -9 实验结束，容器保留（未删除） ====='
