#!/usr/bin/env bash
# 44.10 事务隔离实验（远程服务器版）
# 前提：远程已存在容器 luban4410-mysql（mysql:8.0.46），本脚本只创建/读取，不删除任何远程对象。
# 用法：NAME=luban4410-mysql bash code/run-remote.sh
set -euo pipefail
NAME=${NAME:-luban4410-mysql}
DIR="$(cd "$(dirname "$0")" && pwd)"
BASE=/root/luban4410
# --force：某条语句报错（如 1205 锁等待超时）后仍继续跑后面的标记语句，才能同步两个会话
MYSQL="docker exec -i $NAME mysql -uroot --force --batch --raw --unbuffered --skip-column-names lab"

# 1) 初始化数据（只在实验库里建表，按项目约定不删除远程任何东西）
docker exec -i "$NAME" mysql -uroot < "$DIR/01-init.sql"

# 2) 事务控制三条（连续 BEGIN / 遇错不回滚 / SAVEPOINT），错误继续执行
echo "===== 0. 事务控制 ====="
docker exec -i "$NAME" mysql -uroot --table --force < "$DIR/03-tx-control.sql" 2>&1

# 3) 两条长连接会话，用 FIFO + 标记语句同步（沿用 run.sh 的做法）
FIFO_A=$BASE/fifo-a; FIFO_B=$BASE/fifo-b; OUT_A=$BASE/out-a.txt; OUT_B=$BASE/out-b.txt
docker exec "$NAME" mkdir -p "$BASE"
rm -f "$FIFO_A" "$FIFO_B" "$OUT_A" "$OUT_B"
mkfifo "$FIFO_A" "$FIFO_B"
($MYSQL < "$FIFO_A" > "$OUT_A" 2>&1) &
($MYSQL < "$FIFO_B" > "$OUT_B" 2>&1) &
exec 3>"$FIFO_A"
exec 4>"$FIFO_B"
n=0
run() { # sess out-file fd sql
  local s=$1 f=$2 fd=$3 sql=$4
  n=$((n+1)); local tag="@SYNC${s}${n}"
  printf '%s;\n' "$sql" >&$fd
  printf "select '%s';\n" "$tag" >&$fd
  for i in $(seq 1 300); do
    grep -q "$tag" "$f" 2>/dev/null && return 0
    sleep 0.1
  done
  echo "TIMEOUT $tag" >&2; exit 1
}
a() { run A "$OUT_A" 3 "$1"; }
b() { run B "$OUT_B" 4 "$1"; }
hll() { docker exec "$NAME" mysql -uroot -N lab -e "show engine innodb status" \
         | sed 's/\\n/\n/g' | grep -i 'History list length'; }

a "SELECT 'CONN_A' AS step, CONNECTION_ID()"
CONN_A=$(grep '^CONN_A' "$OUT_A" | awk -F'\t' '{print $2}')
echo "会话 A 的 thread_id = $CONN_A"

echo; echo "===== 1. RR：快照读 vs 当前读 ====="
a "SET SESSION transaction_isolation='REPEATABLE-READ'"
a "SELECT 'RR-1 A begin' AS step; BEGIN"
a "SELECT 'RR-2 A 快照读' AS step, k FROM t WHERE id=1"
b "SELECT 'RR-3 B 更新并提交' AS step; UPDATE t SET k=k+1 WHERE id=1"
a "SELECT 'RR-4 A 再快照读' AS step, k FROM t WHERE id=1"
a "SELECT 'RR-5 A 当前读 for update' AS step, k FROM t WHERE id=1 FOR UPDATE"
a "SELECT 'RR-6 A commit' AS step; COMMIT"

echo; echo "===== 2. RC：每条语句重建视图 ====="
a "SET SESSION transaction_isolation='READ-COMMITTED'"
a "SELECT 'RC-1 A begin' AS step; BEGIN"
a "SELECT 'RC-2 A 读' AS step, k FROM t WHERE id=1"
b "SELECT 'RC-3 B 更新并提交' AS step; UPDATE t SET k=k+1 WHERE id=1"
a "SELECT 'RC-4 A 再读' AS step, k FROM t WHERE id=1"
a "SELECT 'RC-5 A commit' AS step; COMMIT"

echo; echo "===== 3. 一致性快照的建立时机 ====="
a "SET SESSION transaction_isolation='REPEATABLE-READ'"
a "SELECT 'CS-1 A with consistent snapshot' AS step; START TRANSACTION WITH CONSISTENT SNAPSHOT"
a "SELECT 'CS-2 A 读' AS step, k FROM t WHERE id=1"
b "SELECT 'CS-3 B 更新并提交' AS step; UPDATE t SET k=k+1 WHERE id=1"
a "SELECT 'CS-4 A 再读' AS step, k FROM t WHERE id=1"
a "SELECT 'CS-5 A commit' AS step; COMMIT"

echo; echo "===== 4. 幻读：快照读看不见，当前读看得见 ====="
a "SELECT 'PH-1 A begin' AS step; BEGIN"
a "SELECT 'PH-2 A 快照读 count' AS step, COUNT(*) FROM t2 WHERE id>=1"
b "SELECT 'PH-3 B 插入 id=4' AS step; INSERT INTO t2 VALUES (4,4)"
a "SELECT 'PH-4 A 再快照读 count' AS step, COUNT(*) FROM t2 WHERE id>=1"
a "SELECT 'PH-5 A 当前读 count for update' AS step, COUNT(*) FROM t2 WHERE id>=1 FOR UPDATE"
a "SELECT 'PH-6 A commit' AS step; COMMIT"

echo; echo "===== 5. 写偏斜：两个事务各读各写，双方都提交 ====="
a "DROP TABLE IF EXISTS duty"
b "SELECT '等待建表' AS step"
a "CREATE TABLE duty (id INT PRIMARY KEY, name VARCHAR(20), oncall INT) ENGINE=InnoDB"
a "INSERT INTO duty VALUES (1,'Alice',1),(2,'Bob',1)"
a "SET SESSION transaction_isolation='REPEATABLE-READ'"
b "SET SESSION transaction_isolation='REPEATABLE-READ'"
a "SELECT 'WS-A1 start' AS step; START TRANSACTION WITH CONSISTENT SNAPSHOT"
b "SELECT 'WS-B1 start' AS step; START TRANSACTION WITH CONSISTENT SNAPSHOT"
a "SELECT 'WS-A2 读到在岗人数' AS step, COUNT(*) FROM duty WHERE oncall=1"
b "SELECT 'WS-B2 读到在岗人数' AS step, COUNT(*) FROM duty WHERE oncall=1"
a "SELECT 'WS-A3 自己下班' AS step; UPDATE duty SET oncall=0 WHERE id=1"
b "SELECT 'WS-B3 自己下班' AS step; UPDATE duty SET oncall=0 WHERE id=2"
a "SELECT 'WS-A4 commit' AS step; COMMIT"
b "SELECT 'WS-B4 commit' AS step; COMMIT"
a "SELECT 'WS-最终在岗人数' AS step, COUNT(*) FROM duty WHERE oncall=1"

echo; echo "===== 6. 修复：当前读 + 条件更新 ====="
a "UPDATE duty SET oncall=1 WHERE id IN (1,2)"
a "UPDATE duty SET oncall=0 WHERE id=1"
a "BEGIN"
b "BEGIN"
b "SET SESSION innodb_lock_wait_timeout=3"
a "SELECT 'FX-A1 加锁读在岗人数' AS step, COUNT(*) FROM duty WHERE oncall=1 FOR UPDATE"
a "SELECT 'FX-A2 看到只剩 1 人、拒绝下班' AS step, COUNT(*) FROM duty WHERE oncall=1 FOR UPDATE"
b "SELECT 'FX-B1 第二个事务也要加锁读' AS step; SELECT COUNT(*) FROM duty WHERE oncall=1 FOR UPDATE"
a "SELECT 'FX-A3 commit' AS step; COMMIT"
b "SELECT 'FX-B4 commit' AS step; COMMIT"

echo; echo "===== 7. 失败路径 ====="
b "SELECT 'ER-1 脏隔离级别名' AS step; SET SESSION transaction_isolation='SERIALIZABL'"
a "SELECT 'ER-2 A 持锁不提交' AS step; BEGIN; UPDATE big SET k=k+1 WHERE id=1"
b "SELECT 'ER-3 B 等待 3 秒后报错' AS step; BEGIN; UPDATE big SET k=k+1 WHERE id=1"
a "SELECT 'ER-4 A commit' AS step; COMMIT"
b "SELECT 'ER-5 B rollback' AS step; ROLLBACK"

echo; echo "===== 8. 长事务：HLL 基线与老视图对照 ====="
echo "--- 8.1 基线 ---"; hll
a "SET SESSION transaction_isolation='REPEATABLE-READ'"
a "SELECT 'LT-1 A begin' AS step; BEGIN"
a "SELECT 'LT-2 A 建视图' AS step, SUM(k) FROM big"
docker exec "$NAME" mysql -uroot -t lab \
  -e "SELECT trx_id, trx_state, trx_started, trx_isolation_level, trx_rows_modified \
      FROM information_schema.innodb_trx WHERE trx_mysql_thread_id = $CONN_A"
echo "--- 8.2 B 用 200 个独立事务更新 200 行，A 的旧视图还在 ---"
for i in $(seq 1 200); do echo "UPDATE big SET k=k+1 WHERE id=$i;"; done \
  | docker exec -i "$NAME" mysql -uroot lab
hll
echo "--- 8.3 A 提交后每 2 秒看一次 HLL ---"
a "SELECT 'LT-3 A commit' AS step; COMMIT"
for i in 1 2 3 4 5; do sleep 2; printf 'commit+%-2ds ' "$((i*2))"; hll; done

echo; echo "===== A 会话输出 ====="
grep -v '^@SYNC' "$OUT_A"
echo "===== B 会话输出 ====="
grep -v '^@SYNC' "$OUT_B"
exec 3>&-; exec 4>&-
