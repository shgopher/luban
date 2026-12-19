#!/bin/sh
# 69.4 生产版：在 alpine:3.20 容器内用 sqlite3 3.45.3 跑四件事
#   1 建表与 WAL 模式；2 重复 seq 幂等；3 kill -9 崩溃恢复；4 备份/恢复/重放；5 清理与空间账
# 全部数据落在容器内 /tmp，容器 --rm 后不留痕。
set -u
DB=${DB:-/tmp/edge.db}
BAK=/tmp/edge.db.bak
SQL=$(dirname "$0")/outbox.sql

say() { printf '\n=== %s ===\n' "$1"; }

say "0 环境"
echo "sqlite3: $(sqlite3 --version)"
echo "kernel:  $(uname -srm)"

say "1 建表与 WAL 模式（可抄）"
rm -f "$DB" "$DB-wal" "$DB-shm" "$BAK"
sqlite3 "$DB" < "$SQL"
echo "journal_mode=$(sqlite3 "$DB" 'PRAGMA journal_mode;') synchronous=$(sqlite3 "$DB" 'PRAGMA synchronous;')"
sqlite3 "$DB" "SELECT device_id,seq,topic,length(payload) AS payload_bytes FROM outbox; SELECT device_id,seq FROM outbox_ack;"

say "2 失败路径 A：重复上报同一个 seq（幂等键挡住）"
echo "-- 直接 INSERT，主键冲突报错："
sqlite3 "$DB" "INSERT INTO outbox(device_id,seq,topic,payload,ts) VALUES ('gw-1001',1001,'dev/1/temp',x'7b2274223a32332e357d',1700000000000);" 2>&1
echo "naive_insert_rc=$?"
echo "-- 改成 ON CONFLICT DO NOTHING，重复写入不报错也不多行："
sqlite3 "$DB" "INSERT INTO outbox(device_id,seq,topic,payload,ts) VALUES ('gw-1001',1001,'dev/1/temp',x'7b2274223a32332e357d',1700000000000) ON CONFLICT(device_id,seq) DO NOTHING; SELECT 'changes='||changes(); SELECT 'rows_for_1001='||count(*) FROM outbox WHERE device_id='gw-1001' AND seq=1001;"

say "3 失败路径 B：kill -9（已提交保留、未提交回滚）"
# 提交 1002..1011（1001 已在步骤 1 写入），ack 推进到 1005（1006..1011 仍待补传）
sqlite3 "$DB" "BEGIN; WITH RECURSIVE n(i) AS (VALUES(2) UNION ALL SELECT i+1 FROM n WHERE i<11) INSERT INTO outbox SELECT 'gw-1001', 1000+i, 'dev/1/temp', zeroblob(200), 1700000000000+i FROM n; INSERT INTO outbox_ack(device_id,seq) VALUES('gw-1001',1005) ON CONFLICT(device_id) DO UPDATE SET seq=max(seq,excluded.seq); COMMIT;"
# 另起一个事务写 1012，写到一半把进程 kill -9
rm -f /tmp/feed; mkfifo /tmp/feed
sqlite3 "$DB" < /tmp/feed &
pid=$!
exec 3>/tmp/feed
printf "BEGIN;\nINSERT INTO outbox VALUES('gw-1001',1012,'dev/1/temp',zeroblob(200),1700000000012);\n" >&3
sleep 0.5
kill -9 "$pid" 2>/dev/null
wait "$pid"; rc=$?
exec 3>&-
rm -f /tmp/feed
echo "kill9_wait_rc=$rc"
sqlite3 "$DB" "PRAGMA integrity_check; SELECT 'rows='||count(*)||' max_seq='||max(seq) FROM outbox; SELECT 'ack='||seq FROM outbox_ack WHERE device_id='gw-1001'; SELECT 'replay='||count(*)||' first='||min(seq)||' last='||max(seq) FROM outbox WHERE device_id='gw-1001' AND seq > (SELECT seq FROM outbox_ack WHERE device_id='gw-1001');"

say "4 可退：备份、误改、恢复、幂等重放"
sqlite3 "$DB" ".backup '$BAK'"
echo "backup_bytes=$(wc -c < "$BAK")"
# 模拟一次错误的升级脚本：删掉 1009..1010 并把 ack 倒回 1000
sqlite3 "$DB" "DELETE FROM outbox WHERE device_id='gw-1001' AND seq > 1008; UPDATE outbox_ack SET seq=1000 WHERE device_id='gw-1001';"
echo "after_bad_upgrade: $(sqlite3 "$DB" "SELECT 'rows='||count(*)||' max_seq='||max(seq) FROM outbox; SELECT 'ack='||seq FROM outbox_ack WHERE device_id='gw-1001';" | tr '\n' ' ')"
# 停上行泵（本 demo 无常驻进程），用备份覆盖 DB 并清掉旧 WAL
rm -f "$DB-wal" "$DB-shm"
cp "$BAK" "$DB"
echo "after_restore: $(sqlite3 "$DB" "SELECT 'rows='||count(*)||' max_seq='||max(seq) FROM outbox; SELECT 'ack='||seq FROM outbox_ack WHERE device_id='gw-1001';" | tr '\n' ' ')"
echo "重放时重复写 1001：$(sqlite3 "$DB" "INSERT INTO outbox(device_id,seq,topic,payload,ts) VALUES ('gw-1001',1001,'dev/1/temp',x'7b2274223a32332e357d',1700000000000) ON CONFLICT(device_id,seq) DO NOTHING; SELECT 'changes='||changes();")"

say "5 ack 之后清理旧记录 + checkpoint"
sqlite3 "$DB" "DELETE FROM outbox WHERE device_id='gw-1001' AND seq <= (SELECT seq FROM outbox_ack WHERE device_id='gw-1001'); PRAGMA wal_checkpoint(TRUNCATE); SELECT 'remaining='||count(*)||' min_seq='||min(seq)||' max_seq='||max(seq) FROM outbox;"

say "6 空间账：SQLite outbox 1000 条 × 200B 载荷"
DB2=/tmp/size.db
rm -f "$DB2" "$DB2-wal" "$DB2-shm"
sqlite3 "$DB2" "PRAGMA journal_mode=WAL; CREATE TABLE outbox(device_id TEXT NOT NULL, seq INTEGER NOT NULL, topic TEXT NOT NULL, payload BLOB NOT NULL, ts INTEGER NOT NULL, PRIMARY KEY(device_id, seq)); BEGIN; WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<1000) INSERT INTO outbox SELECT 'gw-1001', 1000+i, 'dev/1/temp', zeroblob(200), 1700000000+i FROM n; COMMIT; PRAGMA wal_checkpoint(TRUNCATE);"
echo "db_bytes=$(wc -c < "$DB2") page_count=$(sqlite3 "$DB2" 'PRAGMA page_count;') page_size=$(sqlite3 "$DB2" 'PRAGMA page_size;') rows=$(sqlite3 "$DB2" 'SELECT count(*) FROM outbox;')"
