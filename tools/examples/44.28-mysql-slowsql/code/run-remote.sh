#!/usr/bin/env bash
# 44.28 远程复现（只创建/写入，不删除任何远程对象）
set -uo pipefail
P=33280
N=luban4428-mysql
IMG=docker.m.daocloud.io/library/mysql:8.0.46
D=/root/luban4428
M() { mysql -h127.0.0.1 -P"$P" -uroot --protocol=TCP "$@"; }

echo "=== 0/6 环境 ==="
date -u
uname -a
echo "镜像：$IMG  容器：$N  端口：127.0.0.1:$P"
mkdir -p "$D"
if ! docker ps -a --format '{{.Names}}' | grep -qx "$N"; then
  echo "创建容器（不删除任何既有容器）"
  docker run -d --name "$N" -p "127.0.0.1:$P:3306" \
    -e MYSQL_ALLOW_EMPTY_PASSWORD=yes -e MYSQL_ROOT_HOST=% "$IMG" \
    --innodb-buffer-pool-size=128M --max-connections=200
fi
READY=0
for i in $(seq 1 120); do
  if M -e 'SELECT 1' >/dev/null 2>&1; then READY=1; break; fi
  sleep 1
done
if [ "$READY" -ne 1 ]; then echo "MySQL 未就绪"; docker logs --tail 30 "$N"; exit 1; fi
M -t -e "SELECT VERSION() AS version, @@transaction_isolation AS isolation,
  @@innodb_page_size AS page_size, ROUND(@@innodb_buffer_pool_size/1024/1024) AS bp_mb,
  @@max_connections AS max_connections;"

echo "=== 1/6 建表灌数（4 张表 x 5 万行；不执行任何 DROP）==="
t0=$(date +%s.%N)
sed -e 's/CREATE DATABASE IF NOT EXISTS lab;/CREATE DATABASE IF NOT EXISTS lab4428;/' \
    -e 's/USE lab;/USE lab4428;/' -e '/DROP TABLE/d' "$D/sql/00-schema.sql" | M -t
t1=$(date +%s.%N)
echo "灌数耗时（秒）：$(awk -v a="$t0" -v b="$t1" 'BEGIN{printf "%.2f", b-a}')"

echo "=== 2/6 案例一：隐式类型转换 / 函数 / id+1 ==="
for f in 10-exp1-implicit-cast.sql 11-exp2-function.sql; do
  echo "---- $f ----"
  sed 's/USE lab;/USE lab4428;/' "$D/sql/$f" | M -t
done

echo "=== 3/6 案例二/三：前缀索引 + count(*)==="
for f in 12-exp3-prefix-index.sql 13-exp4-count.sql; do
  echo "---- $f ----"
  sed 's/USE lab;/USE lab4428;/' "$D/sql/$f" | M -t
done

echo "=== 4/6 案例四/五：order by + 随机 ==="
for f in 14-exp5-orderby.sql 15-exp6-random.sql; do
  echo "---- $f ----"
  sed 's/USE lab;/USE lab4428;/' "$D/sql/$f" | M -t
done

echo "=== 5/6 案例七：MDL 与行锁等待（远程临时文件只写不删）==="
echo "--- 7.1 等 MDL ---"
M -e "USE lab4428; LOCK TABLES words WRITE; DO SLEEP(10); UNLOCK TABLES;" >"$D/mdl-blocker.out" 2>&1 &
B1=$!
sleep 1
M -e "USE lab4428; SET SESSION lock_wait_timeout=8; SELECT COUNT(*) FROM words;" >"$D/mdl-blocked.out" 2>&1 &
W1=$!
sleep 1
M -t -e "SELECT id, command, time, state, LEFT(info,40) AS info FROM information_schema.processlist WHERE state LIKE '%metadata lock%' OR info LIKE '%COUNT(*)%';"
M -t -e "SELECT waiting_pid, blocking_pid, object_name, waiting_query FROM sys.schema_table_lock_waits;"
wait "$W1"
cat "$D/mdl-blocked.out"
wait "$B1" 2>/dev/null

echo "--- 7.2 等行锁 ---"
M -e "USE lab4428; BEGIN; UPDATE words SET word='locked' WHERE id=1; DO SLEEP(10); COMMIT;" >"$D/row-blocker.out" 2>&1 &
B2=$!
sleep 1
M -e "USE lab4428; SET SESSION innodb_lock_wait_timeout=8; SELECT * FROM words WHERE id=1 LOCK IN SHARE MODE;" >"$D/row-blocked.out" 2>&1 &
W2=$!
sleep 1
M -t -e "SELECT waiting_pid, blocking_pid, waiting_query, blocking_query FROM sys.innodb_lock_waits;"
wait "$W2"
cat "$D/row-blocked.out"
wait "$B2" 2>/dev/null

echo "=== 6/6 案例八：长事务 + 10 万次单行更新，一致性读回放 undo 版本链 ==="
M -t -e "USE lab4428; CREATE TABLE IF NOT EXISTS t8 (id INT PRIMARY KEY, c INT NOT NULL) ENGINE=InnoDB; INSERT INTO t8 (id,c) VALUES (1,1); SELECT * FROM t8;"
cat > "$D/updates.sql" <<'SQL'
USE lab4428;
BEGIN;
SQL
yes 'UPDATE t8 SET c=c+1 WHERE id=1;' | head -n 100000 >> "$D/updates.sql"
printf 'COMMIT;\nSELECT c AS b_final FROM t8 WHERE id=1;\n' >> "$D/updates.sql"
cat > "$D/a-session.sql" <<'SQL'
USE lab4428;
START TRANSACTION WITH CONSISTENT SNAPSHOT;
SELECT c AS a_initial FROM t8 WHERE id=1;
DO SLEEP(100);
SET @t0 = NOW(6);
SELECT c AS a_consistent FROM t8 WHERE id=1;
SELECT TIMESTAMPDIFF(MICROSECOND, @t0, NOW(6))/1000 AS a_consistent_ms;
SET @t1 = NOW(6);
SELECT c AS a_current FROM t8 WHERE id=1 LOCK IN SHARE MODE;
SELECT TIMESTAMPDIFF(MICROSECOND, @t1, NOW(6))/1000 AS a_current_ms;
COMMIT;
SQL
M -t < "$D/a-session.sql" > "$D/a-session.out" 2>&1 &
A=$!
sleep 2
u0=$(date +%s.%N)
M -t < "$D/updates.sql" > "$D/b-session.out" 2>&1
u1=$(date +%s.%N)
echo "10 万次 UPDATE（单事务）耗时秒：$(awk -v a="$u0" -v b="$u1" 'BEGIN{printf "%.2f", b-a}')"
cat "$D/b-session.out"
M -t -e "SELECT trx_id, trx_started, TIMESTAMPDIFF(SECOND,trx_started,NOW()) AS age_s, LEFT(trx_query,40) AS q FROM information_schema.innodb_trx;"
wait "$A"
echo "--- 会话 A（读视图在更新前建立）---"
cat "$D/a-session.out"
echo "=== 全部完成 ==="
