#!/usr/bin/env bash
# 在远程 Linux 上跑；只创建，不删除任何已有对象。
set -euo pipefail
cd "$(dirname "$0")"

NAME=luban4418-pg
PORT=55418
VOL=luban4418data

if ! docker ps -a --format '{{.Names}}' | grep -qx "$NAME"; then
  docker volume create "$VOL" >/dev/null
  docker run -d --name "$NAME" \
    -e POSTGRES_PASSWORD=luban4418 \
    -p "127.0.0.1:${PORT}:5432" \
    --memory 640m --cpus 1 \
    -v "${VOL}:/var/lib/postgresql/data" \
    pgvector/pgvector:pg17 >/dev/null
  echo "容器 $NAME 已创建"
else
  echo "容器 $NAME 已存在，直接使用"
fi

for i in $(seq 1 30); do
  if docker exec "$NAME" pg_isready -U postgres >/dev/null 2>&1; then
    echo "Postgres 就绪：第 ${i} 秒"
    break
  fi
  sleep 1
done

PSQL="docker exec -i $NAME psql -U postgres -d vlab -v ON_ERROR_STOP=1"
if ! docker exec "$NAME" psql -U postgres -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='vlab'" | grep -q 1; then
  docker exec "$NAME" psql -U postgres -d postgres -c 'CREATE DATABASE vlab' >/dev/null
fi

echo '=== 建表 ==='
$PSQL < 01-schema.sql
echo '=== 灌数据 ==='
GOFLAGS='-p=1' go run . -mode=load -per=4000
echo '=== 复制到分区表 ==='
$PSQL -c 'INSERT INTO docs4418_part (id, tenant, body, emb) SELECT id, tenant, body, emb FROM docs4418'
echo '=== 建索引 ==='
$PSQL < 02-index.sql
echo '=== 召回 ==='
GOFLAGS='-p=1' go run . -mode=recall -queries=20 -k=10
echo '=== 三种过滤的 EXPLAIN ==='
$PSQL < 03-explain.sql
echo '=== 前/后过滤与分区过滤实测 ==='
GOFLAGS='-p=1' go run . -mode=filter -k=10
echo '=== 失败路径 ==='
docker exec -i "$NAME" psql -U postgres -d vlab < 04-fail.sql || true
echo '=== 可退 ==='
$PSQL < 05-rollback.sql
echo '全部完成。按约定未删除任何远程对象。'
