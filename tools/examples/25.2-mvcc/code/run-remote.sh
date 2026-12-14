#!/usr/bin/env bash
# 25.2 MVCC 生产实验：PostgreSQL 16.4（docker 镜像 postgres:16.4）。
# 约定：只创建表并写入数据，不删除远程任何容器、镜像、文件或数据。
# 重跑时换一个表名环境变量，例如 TB=mvcc_demo_252b bash run-remote.sh。
set -uo pipefail

NAME=${NAME:-luban252-pg}
TB=${TB:-mvcc_demo_252}
PSQL="docker exec $NAME psql -U postgres -d postgres -X -P pager=off"

q() { docker exec "$NAME" psql -U postgres -d postgres -X -P pager=off -v ON_ERROR_STOP=0 -c "$1" 2>&1; }
sess() { docker exec -i "$NAME" psql -U postgres -d postgres -X -q -P pager=off -v ON_ERROR_STOP=0; }
say() { printf '\n===== %s =====\n' "$1"; }

say 'ENV / 版本与容器'
q 'select version();'
docker inspect -f '{{.Config.Image}} {{.State.Status}} {{.Created}}' "$NAME" 2>&1

say 'SETUP / 建表（autovacuum 关闭，避免实验数字被后台清理打乱）'
existing=$(q "select to_regclass('public.$TB');")
case "$existing" in
  *"$TB"*)
    printf '表 %s 已存在；本次不删不改旧数据，请换 TB 环境变量重跑。\n' "$TB"
    exit 3
    ;;
esac
q "create table $TB (id int primary key, balance int, payload text) with (autovacuum_enabled=false);"
q "insert into $TB values (1, 100, 'init');"
q "select * from $TB;"

say 'EXP1 / RR 事务内两次快照读 + 当前读'
(
  echo "select 'RR-A-1 before begin', balance from $TB where id=1;"
  echo 'begin isolation level repeatable read;'
  echo "select 'RR-A-2 first snapshot read', balance from $TB where id=1;"
  echo 'select pg_sleep(8);'
  echo "select 'RR-A-3 second snapshot read', balance from $TB where id=1;"
  echo "select 'RR-A-4 current read for update', balance from $TB where id=1 for update;"
  echo 'commit;'
) | sess > /tmp/luban252-exp1.log 2>&1 &
P1=$!
sleep 2
q "update $TB set balance=200 where id=1;"
wait $P1
cat /tmp/luban252-exp1.log

say 'EXP1b / RC 事务里的当前读：看到最新已提交值'
(
  echo 'begin isolation level read committed;'
  echo "select 'RC-current-read-for-update', balance from $TB where id=1 for update;"
  echo "select 'RC-plain-read-in-same-txn', balance from $TB where id=1;"
  echo 'commit;'
) | sess 2>&1

say 'EXP2 / RC 事务内两次读，语句各自取快照'
(
  echo 'begin isolation level read committed;'
  echo "select 'RC-B-1 first read', balance from $TB where id=1;"
  echo 'select pg_sleep(6);'
  echo "select 'RC-B-2 second read', balance from $TB where id=1;"
  echo 'commit;'
) | sess > /tmp/luban252-exp2.log 2>&1 &
P2=$!
sleep 2
q "update $TB set balance=300 where id=1;"
wait $P2
cat /tmp/luban252-exp2.log

say 'EXP3 / 只读长事务挡住清理：最老事务 + 2000 次更新 + dead tuple'
(
  echo 'begin isolation level repeatable read;'
  echo "select 'LONG-A-established', count(*) from $TB;"
  echo 'select pg_sleep(30);'
  echo 'commit;'
) | sess > /tmp/luban252-exp3.log 2>&1 &
P3=$!
sleep 2
q "select pid, state, now()-xact_start as age, left(query, 70) as query from pg_stat_activity where backend_type='client backend' and xact_start is not null order by xact_start limit 3;"
q 'select pg_stat_force_next_flush();' > /dev/null
q "select 'BEFORE-UPDATES', n_live_tup, n_dead_tup from pg_stat_user_tables where relname='$TB';"
# 用单个 psql 会话连发 2000 条 UPDATE，避免每条新建连接的开销把长事务熬过期
{
  for i in $(seq 1 2000); do
    echo "update $TB set payload=repeat('x',200) where id=1;"
  done
} | sess > /tmp/luban252-exp3-updates.log 2>&1
q 'select pg_stat_force_next_flush();' > /dev/null
q "select 'WHILE-LONG-SNAPSHOT', n_live_tup, n_dead_tup from pg_stat_user_tables where relname='$TB';"
wait $P3
q 'select pg_stat_force_next_flush();' > /dev/null
cat /tmp/luban252-exp3.log
q "select 'AFTER-LONG-COMMIT', n_live_tup, n_dead_tup from pg_stat_user_tables where relname='$TB';"
say '可退：VACUUM 回收死版本'
q "vacuum (verbose) $TB;"
q "select 'AFTER-VACUUM', n_live_tup, n_dead_tup from pg_stat_user_tables where relname='$TB';"

say 'EXP4 / 失败路径一：RR 下先读后写，别人先提交'
(
  echo 'begin isolation level repeatable read;'
  echo "select 'SI-A-first-read', balance from $TB where id=1;"
  echo 'select pg_sleep(5);'
  echo "update $TB set balance=balance+1 where id=1;"
  echo 'commit;'
) | sess > /tmp/luban252-exp4.log 2>&1 &
P4=$!
sleep 2
q "update $TB set balance=999 where id=1;"
wait $P4
cat /tmp/luban252-exp4.log

say 'EXP5 / 失败路径二：隔离级别名写错'
q 'begin isolation level repeatable reed;'

say 'EXP6 / 失败路径三：statement_timeout 打断锁等待'
(
  echo "set statement_timeout='2s';"
  echo 'begin;'
  echo "update $TB set payload='held' where id=1;"
  echo 'select pg_sleep(6);'
  echo 'commit;'
) | sess > /tmp/luban252-exp6.log 2>&1 &
P6=$!
sleep 2
q "set statement_timeout='3s'; select 'RC-B-lock-read', balance from $TB where id=1 for update;"
wait $P6
cat /tmp/luban252-exp6.log
q "select 'FINAL', balance from $TB where id=1;"

say 'DONE / 未删除任何远程对象；临时日志文件保留在 /tmp/luban252-*.log'
