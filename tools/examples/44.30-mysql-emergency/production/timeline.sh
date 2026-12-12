#!/usr/bin/env bash
# 44.30 值班时间线复刻：在远程容器里造长事务 -> 巡检 -> KILL -> 观察回滚。
# 只写自己的库表与会话，不删除远程任何对象；所有输出用 tee 留痕。
set -u
C=luban4430-mysql
PW="${LUBAN4430_PW:?请先 export LUBAN4430_PW=<实验库 root 密码>}"
Q() { docker exec "$C" mysql -h127.0.0.1 -uroot -p"$PW" -e "$1" 2>/dev/null; }
say() { printf '%s %s\n' "$(date '+%H:%M:%S')" "$*"; }

say "告警：业务反馈订单表更新卡住，值班开始"
say "T0 关键参数：$(Q 'SELECT CONCAT("max_connections=",@@max_connections," threads_running=", (SELECT COUNT(*) FROM information_schema.processlist WHERE command="Query"))' | tail -1)"

say "T0+0s 另起会话：更新 qr_demo 5 万行后不提交"
docker exec "$C" mysql -h127.0.0.1 -uroot -p"$PW" -e "BEGIN; UPDATE luban4430.qr_demo SET c=c+1 WHERE id<=50000; DO SLEEP(120);" >/dev/null 2>&1 &
BGPID=$!

TID=""
for i in $(seq 1 120); do
  TID="$(Q 'SELECT trx_mysql_thread_id FROM information_schema.innodb_trx WHERE trx_rows_modified>=50000 LIMIT 1' | tail -1)"
  [ -n "$TID" ] && break
  sleep 0.5
done
[ -z "$TID" ] && { say "长事务未就绪，退出"; exit 1; }

say "T0+${i}s 大事务已出现，线程 id=$TID"
Q "SELECT trx_id,trx_state,trx_started,trx_rows_modified,trx_mysql_thread_id FROM information_schema.innodb_trx WHERE trx_mysql_thread_id=$TID"
Q 'SELECT COUNT(*) AS data_locks, SUM(lock_status="WAITING") AS waiting FROM performance_schema.data_locks'

say "T0+${i}s 巡检 SQL 给出四个维度"
Q 'SELECT (SELECT COUNT(*) FROM information_schema.processlist) AS conns, (SELECT COUNT(*) FROM information_schema.processlist WHERE command="Query") AS running, (SELECT COUNT(*) FROM information_schema.innodb_trx) AS trx, (SELECT COUNT(*) FROM information_schema.innodb_trx WHERE trx_rows_modified>10000) AS big_trx, (SELECT COUNT(*) FROM performance_schema.data_locks WHERE lock_status="WAITING") AS lock_waiters'

say "T0+${i}s 判断：行数 5 万，先评估回滚成本；阻塞面为本表写操作，执行止血"
Q "KILL CONNECTION $TID"
START=$SECONDS
for j in $(seq 1 60); do
  ROW="$(Q "SELECT CONCAT(trx_state,' rows_modified=',trx_rows_modified,' op=',IFNULL(trx_operation_state,'-')) FROM information_schema.innodb_trx WHERE trx_mysql_thread_id=$TID" | tail -1)"
  if [ -n "$ROW" ]; then
    say "T0+$((i+SECONDS-START))s $ROW"
  else
    say "T0+$((i+SECONDS-START))s 事务从 innodb_trx 消失，回滚结束"
    break
  fi
  sleep 0.3
done

say "收尾：不删除任何远程对象，只结束自己创建的后台客户端"
kill "$BGPID" 2>/dev/null || true
wait "$BGPID" 2>/dev/null || true
Q "SHOW GLOBAL STATUS LIKE 'Com_kill'"
