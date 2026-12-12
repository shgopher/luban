#!/usr/bin/env bash
# 64.0 向量库上手：一条命令跑完「装 → 起 → 连 → 验 → 五条失败路径」，回显逐段打印。
# 退场用 ./teardown.sh；本脚本只碰 pgv640 的容器和卷，不动别的容器。
set -uo pipefail
cd "$(dirname "$0")"

CONT=pgv640
VOL=pgv640data
PORT=55432
IMAGE=pgvector/pgvector:pg17
DSN="postgres://postgres:luban_demo_64@127.0.0.1:${PORT}/demo?default_query_exec_mode=simple_protocol"

say() { printf '\n$ %s\n' "$*"; }
psqlf() { docker exec -i "$CONT" psql -U postgres -d demo -v ON_ERROR_STOP=1 < "$1"; }

# ── 装 ───────────────────────────────────────────────────────────────
say "docker pull $IMAGE"
docker pull "$IMAGE" | tail -2

say "docker rm -f $CONT; docker volume rm $VOL; docker volume create $VOL  （从零开始）"
docker rm -f "$CONT" >/dev/null 2>&1 || true
docker volume rm "$VOL" >/dev/null 2>&1 || true
docker volume create "$VOL" >/dev/null && echo "卷 $VOL 就绪"

say "docker run -d --name $CONT ... （端口只绑回环，内存上限 512m）"
docker run -d --name "$CONT" \
  -e POSTGRES_PASSWORD=luban_demo_64 \
  -e POSTGRES_DB=demo \
  -e POSTGRES_INITDB_ARGS="--data-checksums" \
  -p 127.0.0.1:${PORT}:5432 \
  -v "$VOL":/var/lib/postgresql/data \
  --memory 512m --cpus 1 \
  "$IMAGE"

# ── 起 ───────────────────────────────────────────────────────────────
say "等 Postgres 接受连接（这台 1 核机器约 5–15 秒）"
for i in $(seq 1 30); do
  if docker exec "$CONT" pg_isready -U postgres -d demo >/dev/null 2>&1; then
    echo "就绪：第 $((i)) 秒"; break
  fi
  sleep 1
done

say "docker exec $CONT psql -U postgres -d demo -c 'select version()'"
docker exec "$CONT" psql -U postgres -d demo -c "select version();"

say "psql < sql/01-enable.sql  （开扩展 + 看版本 + 看类型）"
psqlf sql/01-enable.sql

# ── 连 + 验（小表） ──────────────────────────────────────────────────
say "psql < sql/02-small.sql  （6 条 3 维向量：建表、写入、按余弦取前 3）"
psqlf sql/02-small.sql

# ── 验一：灌 2 万条 ─────────────────────────────────────────────────
say "psql < sql/03-tables.sql  （建大表与评测查询表）"
psqlf sql/03-tables.sql

say "cd bench && go build -o bench . && ./bench -mode=load -n=20000  （2 万条 768 维）"
(cd bench && go build -o bench . && ./bench -mode=load -n=20000)

say "./bench -mode=seed-queries  （写入 5 条评测查询）"
(cd bench && ./bench -mode=seed-queries)

# ── 验二：ivfflat 索引与四种执行计划 ────────────────────────────────
say "psql < sql/04-index.sql  （建 ivfflat，lists=20，并 ANALYZE）"
psqlf sql/04-index.sql

say "psql < sql/05-explain.sql  （全表扫 / probes=1 / 5 / 20 四种计划）"
docker exec -i "$CONT" psql -U postgres -d demo < sql/05-explain.sql

say "./bench -mode=recall -param=ivfflat:1,2,5,10,20  （默认：优化器自己选）"
(cd bench && ./bench -mode=recall -param=ivfflat:1,2,5,10,20 -queries=50 -k=10)

say "./bench -mode=recall -param=ivfflat:1,2,5,10,20 -force-index  （强制走索引）"
(cd bench && ./bench -mode=recall -param=ivfflat:1,2,5,10,20 -queries=50 -k=10 -force-index)

say "psql < sql/07-size.sql  （ivfflat 版本的占用与计划）"
psqlf sql/07-size.sql

# ── 验三：换成 HNSW ─────────────────────────────────────────────────
say "psql < sql/06-hnsw.sql  （删 ivfflat、建 hnsw，m=16 ef_construction=64）"
psqlf sql/06-hnsw.sql

say "psql < sql/07-size.sql  （HNSW 版本的占用与计划）"
psqlf sql/07-size.sql

say "./bench -mode=recall -param=hnsw:10,40,100,200 -force-index  （ef_search 四档）"
(cd bench && ./bench -mode=recall -param=hnsw:10,40,100,200 -queries=50 -k=10 -force-index)

# ── 失败路径 ─────────────────────────────────────────────────────────
say "psql < sql/08-fail.sql  （五条真实失败路径）"
docker exec -i "$CONT" psql -U postgres -d demo < sql/08-fail.sql

echo
echo "全部跑完。退场：./teardown.sh"
