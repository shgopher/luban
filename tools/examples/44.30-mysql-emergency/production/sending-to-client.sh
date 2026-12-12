#!/usr/bin/env bash
# 44.30 网络写阻塞复刻：只创建 big 表，不删除任何远程对象。
set -u
C=luban4430-mysql
PW="${LUBAN4430_PW:?请先 export LUBAN4430_PW=<实验库 root 密码>}"
Q() { docker exec "$C" mysql -h127.0.0.1 -uroot -p"$PW" -e "$1" 2>/dev/null; }
say() { printf '%s %s\n' "$(date '+%H:%M:%S')" "$*"; }

say "准备 big 表（200000 行 × 300B）"
Q "USE luban4430; CREATE TABLE IF NOT EXISTS big (id INT PRIMARY KEY, pad VARCHAR(300) NOT NULL) ENGINE=InnoDB;"
docker exec -i "$C" mysql -h127.0.0.1 -uroot -p"$PW" <<'SQL' 2>/dev/null
USE luban4430;
INSERT IGNORE INTO big (id, pad)
WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<200000)
SELECT n, REPEAT('x', 300) FROM seq;
SQL
Q "SELECT COUNT(*) AS rows, ROUND(SUM(LENGTH(pad))/1024/1024,1) AS payload_mb FROM luban4430.big"

say "客户端 --quick 流式读，但下游管道 40 秒不读"
( docker exec "$C" mysql -h127.0.0.1 -uroot -p"$PW" -N --quick -e "SELECT * FROM luban4430.big" 2>/dev/null | (sleep 40; wc -c) ) >/dev/null 2>&1 &
CPID=$!
sleep 4
BID="$(Q "SELECT id FROM information_schema.processlist WHERE state='Sending to client' LIMIT 1" | tail -1)"
[ -z "$BID" ] && { say "没有 Sending to client 线程，退出"; exit 1; }
say "阻塞线程 id=$BID"
Q "SELECT id,command,time,state,LEFT(info,30) AS info FROM information_schema.processlist WHERE id=$BID"

say "发 KILL QUERY，等 2 秒"
Q "KILL QUERY $BID"
sleep 2
Q "SELECT id,command,time,state,LEFT(info,30) AS info FROM information_schema.processlist WHERE id=$BID"

say "发 KILL CONNECTION"
Q "KILL CONNECTION $BID"
sleep 1
Q "SELECT COUNT(*) AS still_there FROM information_schema.processlist WHERE id=$BID"
kill "$CPID" 2>/dev/null || true
wait "$CPID" 2>/dev/null || true
