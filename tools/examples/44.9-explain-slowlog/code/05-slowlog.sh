#!/bin/bash
# 44.9 生产版：慢日志 → 按指纹聚合 → 逐段耗时
# 在远程宿主机执行；不删除任何已有文件
set -e
C=luban449-mysql
P=luban449pwd
LOG=$(docker exec $C mysql -uroot -p$P -N -e "SELECT @@GLOBAL.slow_query_log_file" 2>/dev/null)

echo "===== 5.1 打开慢日志，阈值设为 0.05 秒 ====="
docker exec $C mysql -uroot -p$P -e "SET GLOBAL slow_query_log=ON; SET GLOBAL long_query_time=0.05; SELECT @@GLOBAL.slow_query_log, @@GLOBAL.long_query_time, @@GLOBAL.slow_query_log_file;" 2>/dev/null
echo "LOG_PATH=$LOG"

echo "===== 5.2 跑四类查询：高频点查 + 低频全扫 + 一次错选计划 ====="
for i in $(seq 1 30); do
  docker exec $C mysql -uroot -p$P -e "USE luban449; SELECT * FROM t WHERE a = $((1000+i));" >/dev/null 2>&1
done
for i in $(seq 1 3); do
  docker exec $C mysql -uroot -p$P -e "USE luban449; SELECT COUNT(*) FROM t2 WHERE b BETWEEN 50000 AND 100000;" >/dev/null 2>&1
done
docker exec $C mysql -uroot -p$P -e "USE luban449; SELECT * FROM t2 WHERE (a BETWEEN 1 AND 1000) AND (b BETWEEN 50000 AND 100000) ORDER BY b LIMIT 1;" >/dev/null 2>&1
docker exec $C mysql -uroot -p$P -e "SELECT SLEEP(0.2);" >/dev/null 2>&1

echo "===== 5.3 慢日志原始条目（尾部 40 行）====="
docker exec $C bash -c "tail -40 $LOG"

echo "===== 5.4 mysqldumpslow 按总耗时排序 ====="
docker exec $C mysqldumpslow -s t -t 10 $LOG

echo "===== 5.5 mysqldumpslow 按次数排序 ====="
docker exec $C mysqldumpslow -s c -t 10 $LOG

echo "===== 5.6 SHOW PROFILE（会话级；8.0 已弃用，仅演示口径）====="
docker exec $C mysql -uroot -p$P --table <<'SQL' 2>/dev/null
USE luban449;
SET profiling = 1;
SELECT COUNT(*) FROM t2 WHERE b BETWEEN 50000 AND 100000;
SELECT * FROM t WHERE a = 12345;
SHOW PROFILES;
SHOW PROFILE CPU, BLOCK IO FOR QUERY 2;
SQL
