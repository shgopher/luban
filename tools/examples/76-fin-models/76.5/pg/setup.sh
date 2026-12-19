#!/usr/bin/env bash
# setup.sh：在远程 Ubuntu 的 Docker 里搭一主一备两台 PostgreSQL 16（仅实验用）
# 用法：bash setup.sh    （清理：bash teardown.sh）
set -euo pipefail
cd "$(dirname "$0")"
IMG=postgres:16-alpine
NET=luban765-net

bash teardown.sh >/dev/null 2>&1 || true
docker network create "$NET" >/dev/null
docker volume create luban765-pg1data >/dev/null
docker volume create luban765-pg2data >/dev/null

# 主库：wal_level=replica 才记足够细的 WAL 给备库抄；wal_log_hints 为回切重建留路
docker run -d --name luban765-pg1 --network "$NET" --network-alias pg1 \
  -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=pgpass \
  -v luban765-pg1data:/var/lib/postgresql/data \
  "$IMG" \
  -c wal_level=replica -c max_wal_senders=10 -c wal_keep_size=256MB \
  -c wal_log_hints=on -c shared_buffers=64MB >/dev/null

for i in $(seq 1 60); do
  docker exec luban765-pg1 pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done

docker exec -i luban765-pg1 psql -U postgres -v ON_ERROR_STOP=1 -q < 01_init.sql
docker exec -i luban765-pg1 psql -U postgres -d auditdb -v ON_ERROR_STOP=1 -q < 02_audit.sql
docker exec -i luban765-pg1 psql -U postgres -d ledgerdb -v ON_ERROR_STOP=1 -q < 03_ledger.sql

# 打开复制通道的认证：0.0.0.0/0 仅实验环境，生产要缩到备库 IP 或网段
docker exec -u postgres luban765-pg1 bash -c \
  "grep -q '^host replication replicator' /var/lib/postgresql/data/pg_hba.conf || echo 'host replication replicator 0.0.0.0/0 scram-sha-256' >> /var/lib/postgresql/data/pg_hba.conf; pg_ctl reload -D /var/lib/postgresql/data" >/dev/null

# 备库：先用一次性容器做基线备份（-R 自动写 primary_conninfo 与 standby.signal）
# 用 IP 而不是容器名：共享实验机负载高时 Docker 内嵌 DNS 偶发 EAI_AGAIN
PG1_IP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' luban765-pg1)
docker run -d --name luban765-pg2-boot --network "$NET" \
  -v luban765-pg2data:/var/lib/postgresql/data "$IMG" sleep 600 >/dev/null
sleep 2
for attempt in 1 2 3; do
  if docker exec -u postgres luban765-pg2-boot \
    env PGPASSWORD=repl_pw pg_basebackup -h "$PG1_IP" -U replicator \
    -D /var/lib/postgresql/data -Fp -Xs -P -R 2>&1 | tail -3; then
    break
  fi
  echo "pg_basebackup 第 $attempt 次失败，重试"
  docker exec -u postgres luban765-pg2-boot bash -c 'rm -rf /var/lib/postgresql/data/*'
  sleep 3
done
docker rm -f luban765-pg2-boot >/dev/null

docker run -d --name luban765-pg2 --network "$NET" --network-alias pg2 \
  -v luban765-pg2data:/var/lib/postgresql/data "$IMG" \
  -c shared_buffers=64MB >/dev/null

for i in $(seq 1 60); do
  docker exec luban765-pg2 pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done

echo "=== 版本 ==="
docker exec luban765-pg1 psql -U postgres -d postgres -tAc "SELECT version();"
echo "=== 主库看到的备库 ==="
docker exec luban765-pg1 psql -U postgres -d postgres -x -c \
  "SELECT application_name, state, sync_state, write_lag, replay_lag FROM pg_stat_replication;"
echo "=== 备库确认自己在回放 ==="
docker exec luban765-pg2 psql -U postgres -d postgres -tAc \
  "SELECT pg_is_in_recovery();"