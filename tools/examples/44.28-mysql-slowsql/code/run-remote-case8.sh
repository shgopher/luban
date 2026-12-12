#!/usr/bin/env bash
# 案例八补测：5 万次更新（约 75s），会话 A 等待 120s 后再读，保证 B 已提交
set -uo pipefail
P=33280
D=/root/luban4428
M() { mysql -h127.0.0.1 -P"$P" -uroot --protocol=TCP "$@"; }
echo "=== 案例八补测：5 万版本 + 当前读对照 ==="
date -u
M -t -e "USE lab4428; CREATE TABLE IF NOT EXISTS t8b (id INT PRIMARY KEY, c INT NOT NULL) ENGINE=InnoDB; INSERT INTO t8b (id,c) VALUES (1,1); SELECT * FROM t8b;"
printf 'USE lab4428;\nBEGIN;\n' > "$D/updates8b.sql"
yes 'UPDATE t8b SET c=c+1 WHERE id=1;' | head -n 50000 >> "$D/updates8b.sql"
printf 'COMMIT;\nSELECT c AS b_final FROM t8b WHERE id=1;\n' >> "$D/updates8b.sql"
cat > "$D/a8b.sql" <<'SQL'
USE lab4428;
START TRANSACTION WITH CONSISTENT SNAPSHOT;
SELECT c AS a_initial FROM t8b WHERE id=1;
DO SLEEP(120);
SET @t0 = NOW(6);
SELECT c AS a_consistent FROM t8b WHERE id=1;
SELECT TIMESTAMPDIFF(MICROSECOND, @t0, NOW(6))/1000 AS a_consistent_ms;
SET @t1 = NOW(6);
SELECT c AS a_current FROM t8b WHERE id=1 LOCK IN SHARE MODE;
SELECT TIMESTAMPDIFF(MICROSECOND, @t1, NOW(6))/1000 AS a_current_ms;
COMMIT;
SQL
M -t < "$D/a8b.sql" > "$D/a8b.out" 2>&1 &
A=$!
sleep 2
u0=$(date +%s.%N)
M -t < "$D/updates8b.sql" > "$D/b8b.out" 2>&1
u1=$(date +%s.%N)
echo "5 万次 UPDATE（单事务）耗时秒：$(awk -v a="$u0" -v b="$u1" 'BEGIN{printf "%.2f", b-a}')"
cat "$D/b8b.out"
wait "$A"
echo "--- 会话 A 结果 ---"
cat "$D/a8b.out"
echo "=== 补测完成 ==="
