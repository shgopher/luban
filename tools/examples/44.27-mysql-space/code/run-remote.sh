#!/usr/bin/env bash
# 44.27 远程复现脚本：在 Ubuntu 24.04 + Docker 上创建 MySQL 8.0.46，跑完全部实验。
# 只创建，不删除：容器 luban4427-mysql、数据库 luban4427、/tmp/luban4427-* 日志都会保留。
set -euo pipefail

NAME="${NAME:-luban4427-mysql}"
IMG="mysql:8.0.46"
DB="${DB:-luban4427}"

if ! docker image inspect "$IMG" >/dev/null 2>&1; then
  echo "== 拉取 $IMG =="
  docker pull "$IMG"
fi

if ! docker ps -a --format '{{.Names}}' | grep -qx "$NAME"; then
  echo "== 创建容器 ${NAME}（不映射端口，不清理） =="
  docker run -d --name "$NAME" \
    -e MYSQL_ALLOW_EMPTY_PASSWORD=yes -e MYSQL_ROOT_HOST='%' \
    "$IMG" --innodb-buffer-pool-size=128M >/dev/null
fi

echo "== 等待 mysqld 完成初始化（临时 server 的 ping 不算） =="
for _ in $(seq 1 180); do
  if docker logs "$NAME" 2>&1 | grep -q 'MySQL init process done'; then break; fi
  sleep 1
done
sleep 2
docker exec "$NAME" mysqladmin -uroot ping

# 无 -i 的函数用于 -e 单行命令，避免子进程抢走脚本 stdin
q()  { docker exec "$NAME" mysql -uroot "$@"; }
qt() { docker exec "$NAME" mysql -uroot -t "$@"; }
# 带 -i 的函数只用于 heredoc / 管道输入
qi()  { docker exec -i "$NAME" mysql -uroot "$@"; }
qti() { docker exec -i "$NAME" mysql -uroot -t "$@"; }
ms() { python3 -c 'import time; print(int(time.time()*1000))'; }

q -e "CREATE DATABASE IF NOT EXISTS $DB;"

echo
echo "== 1. 环境：版本 / 页大小 / 独立表空间 / row log 上限 / 隔离级别 =="
qt -e "SELECT @@version AS version, @@innodb_page_size AS page_size,
              @@innodb_file_per_table AS file_per_table,
              @@innodb_online_alter_log_max_size AS online_log_max,
              @@transaction_isolation AS isolation,
              @@secure_file_priv AS secure_file_priv;"

echo
echo "== 2. 空间回收：DELETE 不缩，OPTIMIZE 缩，TRUNCATE 换文件 =="
qti <<'SQL'
USE luban4427;
SET SESSION cte_max_recursion_depth = 20000;
CREATE TABLE t_space (
  id INT PRIMARY KEY, a INT, pad CHAR(200), KEY (a)
) ENGINE=InnoDB;
INSERT INTO t_space
SELECT n, n % 1000, REPEAT('x',200)
FROM (WITH RECURSIVE s AS (SELECT 1 n UNION ALL SELECT n+1 FROM s WHERE n<10000) SELECT n FROM s) x;
ANALYZE TABLE t_space;
SELECT '初始 10000 行' AS step;
SELECT name, file_size, ROUND(file_size/16384) AS pages
FROM information_schema.innodb_tablespaces WHERE name='luban4427/t_space';
SELECT table_rows, ROUND(data_length/1024/1024,2) AS data_mb,
       ROUND(index_length/1024/1024,2) AS idx_mb,
       ROUND(data_free/1024/1024,2) AS free_mb
FROM information_schema.tables
WHERE table_schema='luban4427' AND table_name='t_space';

DELETE FROM t_space WHERE id % 2 = 0;
ANALYZE TABLE t_space;
SELECT 'DELETE 一半后' AS step;
SELECT COUNT(*) AS rows_left FROM t_space;
SELECT name, file_size, ROUND(file_size/16384) AS pages
FROM information_schema.innodb_tablespaces WHERE name='luban4427/t_space';
SELECT table_rows, ROUND(data_length/1024/1024,2) AS data_mb,
       ROUND(data_free/1024/1024,2) AS free_mb
FROM information_schema.tables
WHERE table_schema='luban4427' AND table_name='t_space';

OPTIMIZE TABLE t_space;
SELECT 'OPTIMIZE 之后' AS step;
SELECT name, file_size, ROUND(file_size/16384) AS pages
FROM information_schema.innodb_tablespaces WHERE name='luban4427/t_space';
SQL

s=$(ms)
q -e "USE luban4427; TRUNCATE TABLE t_space;"
e=$(ms)
echo "TRUNCATE 耗时 $((e-s)) ms"
qt -e "SELECT name, file_size, ROUND(file_size/16384) AS pages FROM information_schema.innodb_tablespaces WHERE name='luban4427/t_space';"
docker exec "$NAME" ls -l /var/lib/mysql/luban4427/t_space.ibd

echo
echo "== 3. 插入顺序：同样 5 万行，随机插入多占多少页 =="
qti <<'SQL'
USE luban4427;
SET SESSION cte_max_recursion_depth = 100000;
CREATE TABLE seq_t (id INT PRIMARY KEY, pad CHAR(200)) ENGINE=InnoDB;
CREATE TABLE rnd_t (id INT PRIMARY KEY, pad CHAR(200)) ENGINE=InnoDB;
INSERT INTO seq_t SELECT n, REPEAT('x',200)
FROM (WITH RECURSIVE s AS (SELECT 1 n UNION ALL SELECT n+1 FROM s WHERE n<50000) SELECT n FROM s) x;
INSERT INTO rnd_t SELECT n, REPEAT('x',200)
FROM (WITH RECURSIVE s AS (SELECT 1 n UNION ALL SELECT n+1 FROM s WHERE n<50000) SELECT n FROM s) x
ORDER BY RAND();
ANALYZE TABLE seq_t, rnd_t;
SELECT name, file_size, ROUND(file_size/16384) AS pages
FROM information_schema.innodb_tablespaces
WHERE name IN ('luban4427/seq_t','luban4427/rnd_t') ORDER BY name;
SELECT table_name, table_rows,
       ROUND(data_length/1024/1024,2) AS data_mb,
       ROUND(data_free/1024/1024,2) AS free_mb
FROM information_schema.tables
WHERE table_schema='luban4427' AND table_name IN ('seq_t','rnd_t') ORDER BY table_name;
SQL

echo
echo "== 4. 在线 DDL：成功 / 报错逐条执行（--force） =="
DDL_LOG="/tmp/luban4427-ddl-output.txt"
docker exec -i "$NAME" mysql -uroot --force -t >"$DDL_LOG" 2>&1 <<'SQL'
USE luban4427;
SET SESSION cte_max_recursion_depth = 20000;
CREATE TABLE ddl_t (id INT PRIMARY KEY, a INT, pad CHAR(200)) ENGINE=InnoDB;
INSERT INTO ddl_t SELECT n, n % 1000, REPEAT('y',200)
FROM (WITH RECURSIVE s AS (SELECT 1 n UNION ALL SELECT n+1 FROM s WHERE n<5000) SELECT n FROM s) x;

SELECT '== 成功 1/6：INSTANT 加列 ==' AS step;
ALTER TABLE ddl_t ADD COLUMN c1 INT, ALGORITHM=INSTANT;
SELECT 'OK: INSTANT 加列 c1' AS result;
ALTER TABLE ddl_t ADD COLUMN c3 INT AFTER a, ALGORITHM=INSTANT;
SELECT 'OK: INSTANT 加列 c3 AFTER a' AS result;
ALTER TABLE ddl_t ADD COLUMN c2 VARCHAR(10) DEFAULT 'x', ALGORITHM=INSTANT;
SELECT 'OK: INSTANT 加列 c2 DEFAULT' AS result;

SELECT '== 报错 1/5：INSTANT 加索引 ==' AS step;
ALTER TABLE ddl_t ADD INDEX idx_c1 (c1), ALGORITHM=INSTANT;
SELECT '== 报错 2/5：INSTANT 带 LOCK ==' AS step;
ALTER TABLE ddl_t ADD COLUMN c4 INT, ALGORITHM=INSTANT, LOCK=NONE;

SELECT '== 成功 4/6：INPLACE + LOCK=NONE 加索引 ==' AS step;
ALTER TABLE ddl_t ADD INDEX idx_a (a), ALGORITHM=INPLACE, LOCK=NONE;
SELECT 'OK: INPLACE 加索引 idx_a' AS result;

SELECT '== 成功 5/6：INPLACE 重建表 ==' AS step;
SELECT name, file_size, ROUND(file_size/16384) AS pages
FROM information_schema.innodb_tablespaces WHERE name='luban4427/ddl_t';
ALTER TABLE ddl_t ENGINE=InnoDB, ALGORITHM=INPLACE, LOCK=NONE;
SELECT name, file_size, ROUND(file_size/16384) AS pages
FROM information_schema.innodb_tablespaces WHERE name='luban4427/ddl_t';
SELECT 'OK: INPLACE 重建表' AS result;

SELECT '== 报错 3/5：改字符集只能 COPY ==' AS step;
ALTER TABLE ddl_t MODIFY pad VARCHAR(200) CHARACTER SET gbk, ALGORITHM=INPLACE;
SELECT '== 报错 4/5：全文索引 LOCK=NONE 被拒 ==' AS step;
ALTER TABLE ddl_t ADD FULLTEXT KEY ft_pad (pad), ALGORITHM=INPLACE, LOCK=NONE;

SELECT '== 成功 6/6：全文索引 LOCK=SHARED 可执行（读锁） ==' AS step;
ALTER TABLE ddl_t ADD FULLTEXT KEY ft_pad (pad), ALGORITHM=INPLACE, LOCK=SHARED;
SELECT 'OK: FULLTEXT 索引 LOCK=SHARED' AS result;

SELECT '== 报错 5/5：有 FULLTEXT 后 INPLACE 重建被拒 ==' AS step;
ALTER TABLE ddl_t ENGINE=InnoDB, ALGORITHM=INPLACE, LOCK=NONE;
SQL
cat "$DDL_LOG"
echo "DDL_OK_COUNT=$(grep -c 'OK:' "$DDL_LOG")"
echo "DDL_ERROR_COUNT=$(grep -c '^ERROR' "$DDL_LOG")"

echo
echo "== 5. 分区表：裁剪 / 约束 / DROP PARTITION =="
qti <<'SQL'
USE luban4427;
SET SESSION cte_max_recursion_depth = 5000;
CREATE TABLE pt (ftime DATETIME NOT NULL, c INT, KEY (ftime)) ENGINE=InnoDB
PARTITION BY RANGE (YEAR(ftime)) (
  PARTITION p2023 VALUES LESS THAN (2024),
  PARTITION p2024 VALUES LESS THAN (2025),
  PARTITION p2025 VALUES LESS THAN (2026),
  PARTITION pmax  VALUES LESS THAN MAXVALUE
);
INSERT INTO pt SELECT DATE_ADD('2023-01-01', INTERVAL n DAY), n
FROM (WITH RECURSIVE s AS (SELECT 0 n UNION ALL SELECT n+1 FROM s WHERE n<1094) SELECT n FROM s) x;
ANALYZE TABLE pt;
SELECT '分区行数' AS step;
SELECT partition_name, table_rows FROM information_schema.partitions
WHERE table_schema='luban4427' AND table_name='pt' ORDER BY partition_ordinal_position;
SELECT 'ftime = 2024-04-01' AS cond; EXPLAIN SELECT * FROM pt WHERE ftime='2024-04-01';
SELECT 'ftime >= 2024-04-01' AS cond; EXPLAIN SELECT * FROM pt WHERE ftime>='2024-04-01';
SELECT 'ftime IN (2023,2025)' AS cond; EXPLAIN SELECT * FROM pt WHERE ftime IN ('2023-06-01','2025-06-01');
SELECT 'c = 5' AS cond; EXPLAIN SELECT * FROM pt WHERE c=5;
SELECT 'YEAR(ftime) = 2024' AS cond; EXPLAIN SELECT * FROM pt WHERE YEAR(ftime)=2024;
SELECT 'DROP PARTITION 之前' AS step; SELECT COUNT(*) AS rows_before FROM pt;
SQL
s=$(ms)
q -e "USE luban4427; ALTER TABLE pt DROP PARTITION p2023;"
e=$(ms)
echo "DROP PARTITION p2023 耗时 $((e-s)) ms"
qt -e "USE luban4427; SELECT COUNT(*) AS rows_after FROM pt;"
docker exec "$NAME" ls -l /var/lib/mysql/luban4427/ | grep 'pt#p' || true

echo "-- 分区键约束的反例（预期 ERROR 1503） --"
qi --force <<'SQL' 2>&1 || true
USE luban4427;
CREATE TABLE pt_bad (id INT NOT NULL AUTO_INCREMENT, ftime DATETIME NOT NULL, PRIMARY KEY(id)) ENGINE=InnoDB
PARTITION BY RANGE (YEAR(ftime)) (PARTITION p0 VALUES LESS THAN (2025), PARTITION p1 VALUES LESS THAN MAXVALUE);
SQL

echo
echo "== 6. 复制表：四条路线，5 万行 =="
qti <<'SQL'
USE luban4427;
SET SESSION cte_max_recursion_depth = 200000;
CREATE TABLE src (id INT PRIMARY KEY, a INT, pad CHAR(100), KEY(a)) ENGINE=InnoDB;
INSERT INTO src SELECT n, n % 1000, REPEAT('y',100)
FROM (WITH RECURSIVE s AS (SELECT 1 n UNION ALL SELECT n+1 FROM s WHERE n<50000) SELECT n FROM s) x;
ANALYZE TABLE src;
SELECT '源表规模' AS step;
SELECT table_rows AS rows_in_src,
       ROUND((data_length+index_length)/1024/1024,2) AS total_mb
FROM information_schema.tables WHERE table_schema='luban4427' AND table_name='src';
SELECT '路线一：CREATE TABLE LIKE + INSERT SELECT' AS step;
CREATE TABLE dst_like LIKE src;
SQL
s=$(ms); q -e "USE luban4427; INSERT INTO dst_like SELECT * FROM src;"; e=$(ms)
echo "LIKE+INSERT 耗时 $((e-s)) ms，行数 $(q -N -e 'SELECT COUNT(*) FROM luban4427.dst_like')"

q -e "USE luban4427; CREATE TABLE dst_csv LIKE src;"
s=$(ms); q -e "USE luban4427; SELECT * FROM src INTO OUTFILE '/var/lib/mysql-files/src4427.csv';"; e=$(ms)
echo "OUTFILE 导出耗时 $((e-s)) ms"
s=$(ms); q -e "USE luban4427; LOAD DATA INFILE '/var/lib/mysql-files/src4427.csv' INTO TABLE dst_csv;"; e=$(ms)
echo "LOAD DATA 导入耗时 $((e-s)) ms，行数 $(q -N -e 'SELECT COUNT(*) FROM luban4427.dst_csv')"

q -e "USE luban4427; CREATE TABLE dst_dump LIKE src;"
s=$(ms)
docker exec "$NAME" bash -c "mysqldump -uroot --single-transaction --no-create-info --skip-disable-keys --add-locks=0 --set-gtid-purged=off luban4427 src | sed 's/INSERT INTO \`src\`/INSERT INTO \`dst_dump\`/' | mysql -uroot luban4427"
e=$(ms)
echo "mysqldump|mysql 耗时 $((e-s)) ms，行数 $(q -N -e 'SELECT COUNT(*) FROM luban4427.dst_dump')"

s=$(ms)
docker exec -i "$NAME" mysql -uroot luban4427 <<'SQL'
CREATE TABLE dst_ts LIKE src;
ALTER TABLE dst_ts DISCARD TABLESPACE;
FLUSH TABLE src FOR EXPORT;
system cp /var/lib/mysql/luban4427/src.cfg /var/lib/mysql/luban4427/dst_ts.cfg;
system cp /var/lib/mysql/luban4427/src.ibd /var/lib/mysql/luban4427/dst_ts.ibd;
system chown mysql:mysql /var/lib/mysql/luban4427/dst_ts.cfg /var/lib/mysql/luban4427/dst_ts.ibd;
UNLOCK TABLES;
ALTER TABLE dst_ts IMPORT TABLESPACE;
SQL
e=$(ms)
echo "可传输表空间耗时 $((e-s)) ms，行数 $(q -N -e 'SELECT COUNT(*) FROM luban4427.dst_ts')"
docker exec "$NAME" ls -l /var/lib/mysql/luban4427/ | grep 'dst_ts' || true

echo
echo "== 7. 共享表空间：DROP TABLE 之后 ibdata1 不缩 =="
echo "-- 建表前 --"; docker exec "$NAME" ls -l /var/lib/mysql/ibdata1
q -e "SET GLOBAL innodb_file_per_table=OFF; USE luban4427;
       CREATE TABLE shared_t (id INT PRIMARY KEY, pad CHAR(200)) ENGINE=InnoDB;
       SET SESSION cte_max_recursion_depth=200000;
       INSERT INTO shared_t SELECT n, REPEAT('z',200)
       FROM (WITH RECURSIVE s AS (SELECT 1 n UNION ALL SELECT n+1 FROM s WHERE n<100000) SELECT n FROM s) x;"
echo "-- 灌 10 万行后 --"; docker exec "$NAME" ls -l /var/lib/mysql/ibdata1
q -e "USE luban4427; DROP TABLE shared_t;"
echo "-- DROP TABLE 后 --"; docker exec "$NAME" ls -l /var/lib/mysql/ibdata1
q -e "SET GLOBAL innodb_file_per_table=ON;"

echo
echo "== 完成：容器 $NAME 与数据库 $DB 均保留 =="
