#!/usr/bin/env bash
# 44.21 SQLite 边界：同一时间只能有一个写者；WAL 只让读写不互斥
set -u
DB=/tmp/luban4421/poc.db
rm -f "$DB" "$DB-wal" "$DB-shm"
sqlite3 "$DB" 'CREATE TABLE t(id INTEGER PRIMARY KEY, v TEXT); INSERT INTO t(v) VALUES ("seed");'

echo '### 回滚日志模式：两个写者同时抢锁'
(
  sqlite3 "$DB" <<'SQL'
BEGIN IMMEDIATE;
INSERT INTO t(v) VALUES('writer-A');
.system sleep 2
COMMIT;
SQL
) > /tmp/luban4421/writerA.txt 2>&1 &
PID=$!
sqlite3 "$DB" "INSERT INTO t(v) VALUES('writer-B');" 2>&1 || true
wait "$PID"
cat /tmp/luban4421/writerA.txt

echo
echo '### 开 WAL 后：写者仍只有一个，但读者不被写者挡住'
sqlite3 "$DB" 'PRAGMA journal_mode=WAL; PRAGMA busy_timeout=0;' 2>&1
(
  sqlite3 "$DB" <<'SQL'
BEGIN IMMEDIATE;
INSERT INTO t(v) VALUES('writer-C');
.system sleep 2
COMMIT;
SQL
) > /tmp/luban4421/writerC.txt 2>&1 &
PID=$!
sqlite3 "$DB" "INSERT INTO t(v) VALUES('writer-D');" 2>&1 || true
echo '读操作（写事务进行中）：'
sqlite3 "$DB" 'SELECT COUNT(*) AS n FROM t;' 2>&1
wait "$PID"
cat /tmp/luban4421/writerC.txt
echo '最终行数：'
sqlite3 "$DB" 'SELECT COUNT(*) AS n FROM t;'
