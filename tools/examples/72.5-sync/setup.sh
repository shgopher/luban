#!/bin/sh
# 72.5 跨地域读写与一致性：两个"地域"容器 + PostgreSQL 16 流复制 + 单向 40ms 延迟。
# 幂等：重复执行只重建本脚本自己的容器与网络（统一 luban725 前缀），不动机器上其它容器。
set -e
PFX=luban725
NET=$PFX-net
A=$PFX-a
B=$PFX-b
SHARE=${SHARE:-/tmp/luban725-share}   # 两个容器共享的目录，用于交换时间戳/LSN
DELAY=${DELAY:-40ms}

docker rm -f $A $B >/dev/null 2>&1 || true
docker network rm $NET >/dev/null 2>&1 || true
docker network create $NET >/dev/null
mkdir -p "$SHARE" && chmod 777 "$SHARE"

# 两个容器各在自己的 eth0 出口加 40ms：去程一次、回程一次 => RTT ≈ 80ms
for c in $A $B; do
  docker run -d --name $c --network $NET --cap-add NET_ADMIN \
    -v "$SHARE":/tmp/share postgres:16-alpine sleep 86400 >/dev/null
  docker exec $c apk add --no-cache iproute2 >/dev/null 2>&1
  docker exec $c tc qdisc add dev eth0 root netem delay $DELAY
  # unix socket 目录：sleep 模式没跑 entrypoint，得自己建，否则 psql/pg_ctl 找不到 socket
  docker exec $c sh -c 'mkdir -p /var/run/postgresql && chown postgres:postgres /var/run/postgresql'
done

# 主库：initdb + 打开流复制所需参数（默认异步，同步模式在 run.sh 里按轮次切）
docker exec -u postgres $A initdb -D /var/lib/postgresql/data -A trust -U postgres >/tmp/initdb-a.log 2>&1
docker exec -u postgres $A sh -c "cat >> /var/lib/postgresql/data/postgresql.conf <<'CONF'
listen_addresses = '*'
wal_level = replica
max_wal_senders = 10
wal_keep_size = 512MB
hot_standby = on
synchronous_standby_names = ''
synchronous_commit = on
CONF"
# 允许任意地址的普通连接与复制连接（实验环境；生产要换 scram + SSL）
docker exec -u postgres $A sh -c "cat >> /var/lib/postgresql/data/pg_hba.conf <<'HBA'
host all all all trust
host replication all all trust
HBA"
# 用 docker exec -d 让 postgres 以前台进程常驻：pg_ctl start 的守护进程会随 exec 会话结束被杀
docker exec -d -u postgres $A postgres -D /var/lib/postgresql/data -c listen_addresses='*'
for i in $(seq 1 60); do docker exec -u postgres $A pg_isready -q && break; sleep 0.5; done

# 备库：basebackup（-R 自动写 primary_conninfo 与 standby.signal）
# PGDATA 是镜像声明的 VOLUME，只能清空内容，不能删目录
docker exec -u postgres $B sh -c 'mkdir -p /var/lib/postgresql/data && find /var/lib/postgresql/data -mindepth 1 -delete'
docker exec -u postgres $B pg_basebackup -h $A -U postgres -D /var/lib/postgresql/data -Fp -Xs -P -R >/tmp/basebackup-b.log 2>&1
# 挂载的卷目录权限是 0777，postgres 拒绝启动；basebackup 后收紧到 0700
docker exec $B chmod 700 /var/lib/postgresql/data
docker exec -d -u postgres $B postgres -D /var/lib/postgresql/data -c listen_addresses='*' 
for i in $(seq 1 60); do docker exec -u postgres $B pg_isready -q && break; sleep 0.5; done
sleep 2

# 五张表：t_stale 判陈旧、t_lat 量提交、t_ryw 量读己之写、t_point/t_big 量读路径
docker exec -u postgres $A psql -q -v ON_ERROR_STOP=1 -c "
CREATE TABLE IF NOT EXISTS t_stale(id int primary key);
CREATE TABLE IF NOT EXISTS t_lat(id bigserial primary key, v int);
CREATE TABLE IF NOT EXISTS t_ryw(id int primary key);
CREATE TABLE IF NOT EXISTS t_point(id int primary key, v text);
CREATE TABLE IF NOT EXISTS t_big(id bigserial primary key, v text);"
docker exec -u postgres $A psql -q -c "INSERT INTO t_point SELECT g, md5(g::text) FROM generate_series(1,1000) g ON CONFLICT DO NOTHING;"
docker exec -u postgres $A psql -q -c "INSERT INTO t_big(v) SELECT md5(g::text) FROM generate_series(1,200000) g;"

echo "=== 主库视角：pg_stat_replication ==="
docker exec -u postgres $A psql -x -c "SELECT client_addr, state, sync_state, write_lag, flush_lag, replay_lag FROM pg_stat_replication;"
echo "=== 备库视角 ==="
docker exec -u postgres $B psql -Atc "SELECT pg_is_in_recovery(), pg_last_wal_replay_lsn() IS NOT NULL, current_setting('hot_standby');"