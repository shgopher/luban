#!/bin/bash
# 44.9 生产版聚合：mysqldumpslow（Perl）+ performance_schema digest（8.0 推荐）
# 不删除远程任何文件
C=luban449-mysql
P=luban449pwd
LOG=$(docker exec $C mysql -uroot -p$P -N -e "SELECT @@GLOBAL.slow_query_log_file" 2>/dev/null)
HOSTLOG=/root/luban449-lab/slow-copy.log

echo "===== 6.1 把容器慢日志拷到宿主机（mysqldumpslow 是 Perl 脚本，跑在宿主机）====="
docker cp $C:$LOG $HOSTLOG
wc -l $HOSTLOG

echo "===== 6.2 mysqldumpslow -s t（按总耗时排序）====="
mysqldumpslow -s t $HOSTLOG

echo "===== 6.3 mysqldumpslow -s c（按次数排序）====="
mysqldumpslow -s c $HOSTLOG

echo "===== 6.4 mysqldumpslow -t 大于不同语句数会 die（真实坑）====="
mysqldumpslow -s t -t 10 $HOSTLOG 2>&1 | head -5 || true

echo "===== 6.5 performance_schema 按 digest 聚合（8.0 推荐，单位为皮秒）====="
docker exec $C mysql -uroot -p$P --table <<'SQL' 2>/dev/null
SELECT LEFT(DIGEST_TEXT, 58) AS sql_fp,
       COUNT_STAR AS cnt,
       ROUND(SUM_TIMER_WAIT/1e9, 1) AS total_ms,
       ROUND(AVG_TIMER_WAIT/1e9, 2) AS avg_ms,
       SUM_ROWS_EXAMINED AS rows_examined,
       SUM_ROWS_SENT AS rows_sent
FROM performance_schema.events_statements_summary_by_digest
WHERE SCHEMA_NAME='luban449'
ORDER BY SUM_TIMER_WAIT DESC
LIMIT 10;
SQL

echo "===== 6.6 SHOW PROFILE 逐段耗时（8.0 弃用，演示口径）====="
docker exec $C mysql -uroot -p$P --table <<'SQL' 2>/dev/null
USE luban449;
SET profiling = 1;
SELECT COUNT(*) FROM t2 WHERE b BETWEEN 50000 AND 100000;
SELECT * FROM t WHERE a = 12345;
SHOW PROFILES;
SHOW PROFILE CPU, BLOCK IO FOR QUERY 2;
SQL
