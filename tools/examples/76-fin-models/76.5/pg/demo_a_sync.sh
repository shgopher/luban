#!/usr/bin/env bash
# demo_a.sh：同步复制 + 备库失联时的写阻塞 + 降级开关（可退）
set -uo pipefail
P1="docker exec -u postgres luban765-pg1 psql -U postgres -d ledgerdb"

echo "### A1 主库建 probe 表并打开同步复制"
$P1 -v ON_ERROR_STOP=1 -c "CREATE TABLE IF NOT EXISTS probe(id bigserial primary key, note text not null, ts timestamptz not null default clock_timestamp());"
$P1 -v ON_ERROR_STOP=1 -c "ALTER SYSTEM SET synchronous_standby_names='*';"
$P1 -v ON_ERROR_STOP=1 -c "ALTER SYSTEM SET synchronous_commit='on';"
$P1 -v ON_ERROR_STOP=1 -c "SELECT pg_reload_conf();"
sleep 3

echo "### A2 主库确认备库处于 sync"
$P1 -x -c "SELECT application_name, state, sync_state, sync_priority FROM pg_stat_replication;"

echo "### A3 停掉备库"
docker stop luban765-pg2 >/dev/null

echo "### A4 同步模式下写入：会话设置 statement_timeout=5s"
# 实测提醒：PG 的同步提交等待在等备库期间不会被 statement_timeout 打断
# （上一轮实测设了 5s 仍等了 5 分 50 秒没返回），所以这里放后台，8 秒后由另一个会话取消。
$P1 -c "SET statement_timeout='5s'; INSERT INTO probe(note) VALUES ('sync-with-standby-down');" > /tmp/a4.out 2>&1 &
A4PID=$!
sleep 8
$P1 -c "SELECT pid, wait_event FROM pg_stat_activity WHERE datname='ledgerdb' AND wait_event='SyncRep';"
$P1 -c "SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE datname='ledgerdb' AND wait_event='SyncRep' AND pid <> pg_backend_pid();"
wait "$A4PID" || true
cat /tmp/a4.out

echo "### A5 降级：清空 synchronous_standby_names，改为异步"
$P1 -c "ALTER SYSTEM SET synchronous_standby_names='';"
$P1 -c "SELECT pg_reload_conf();"
sleep 2
$P1 -c "INSERT INTO probe(note) VALUES ('after-degrade-async');"
$P1 -c "SELECT id, note FROM probe ORDER BY id;"

echo "### A6 重新启动备库并追平"
docker start luban765-pg2 >/dev/null
for i in $(seq 1 90); do
  docker exec luban765-pg2 pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done
sleep 3
$P1 -x -c "SELECT application_name, state, sync_state FROM pg_stat_replication;"
docker exec -u postgres luban765-pg2 psql -U postgres -d ledgerdb -c "SELECT id, note FROM probe ORDER BY id;"