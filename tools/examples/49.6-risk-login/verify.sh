#!/usr/bin/env bash
# 49.6 风险登录与设备指纹：一键复跑
#
# 依赖：Redis 8.x（redis-server / redis-cli 在 PATH 里）、
#      Docker（用来起 PostgreSQL 16-alpine，镜像约 117 MB）、
#      Go 1.21+、首次联网拉 go-redis v9.7.0 与 pgx v5.7.2
# 用法：bash verify.sh
set -u
BASE="$(cd "$(dirname "$0")" && pwd)"
PROD="$BASE/prod"
PRIN="$BASE/principle"

REDIS_PORT=6391
PG_PORT=15433
PG_NAME=luban496-pg
OUT="$BASE/prod/REPORT-prod.txt"
OUTP="$BASE/principle/REPORT-principle.txt"
DSN="postgres://postgres:pgpass@127.0.0.1:${PG_PORT}/risk?sslmode=disable"

say() { printf '\n===== %s =====\n' "$1"; }

start_redis() {
  redis-server --port "$REDIS_PORT" --daemonize yes --save '' --appendonly no
  sleep 0.5
}

start_pg() {
  docker rm -f "$PG_NAME" >/dev/null 2>&1
  docker run -d --rm --name "$PG_NAME" \
    -e POSTGRES_PASSWORD=pgpass -e POSTGRES_DB=risk \
    -p "${PG_PORT}:5432" postgres:16-alpine >/dev/null
  for _ in $(seq 1 30); do
    docker exec "$PG_NAME" pg_isready -U postgres -d risk >/dev/null 2>&1 && return 0
    sleep 1
  done
  echo "PostgreSQL 启动超时"; exit 1
}

redis-cli -p "$REDIS_PORT" PING >/dev/null 2>&1 || start_redis
start_pg

: > "$OUT"

say "0. 环境"
{
  redis-cli -p "$REDIS_PORT" INFO server | grep -E 'redis_version'
  docker exec "$PG_NAME" psql -U postgres -d risk -tAc 'select version()' | cut -c1-40
  go version
  grep -E 'go-redis|pgx' "$PROD/go.mod"
} | tee -a "$OUT"

say "1. 原理版：三层指纹、漂移、找回、评分、阈值（只依赖标准库）"
( cd "$PRIN" && go run . 2>&1 | tee "$OUTP" )

say "2. demo：同一个用户的十步登录"
( cd "$PROD" && go run . -mode demo 2>&1 | tee -a "$OUT" )

say "3. Redis 里的实际键与 TTL（可信设备 30 天 = 2592000 秒）"
{
  echo -n "rsk:devs:u-01H8A 的成员数 = "; redis-cli -p "$REDIS_PORT" ZCARD rsk:devs:u-01H8A
  echo -n "rsk:dev:d-12 的 TTL  = "; redis-cli -p "$REDIS_PORT" TTL rsk:dev:u-01H8A:d-12
  echo -n "rsk:idx 索引条数     = "; redis-cli -p "$REDIS_PORT" --scan --pattern 'rsk:idx:u-01H8A:*' | wc -l
} | tee -a "$OUT"

say "4. 失败路径 A：Redis 不可达 → fail-open"
( cd "$PROD" && go run . -mode demo -redis 127.0.0.1:6399 2>&1 | tee -a "$OUT" )

say "5. 失败路径 B：PostgreSQL 不可达 → 判定照常，事件不落库"
( cd "$PROD" && go run . -mode demo -pg "postgres://postgres:pgpass@127.0.0.1:15999/risk?sslmode=disable" 2>&1 | sed -n "1,4p;/未落库/p" | tee -a "$OUT" )

say "6. 回测：PostgreSQL（一条 SQL）与 Redis Stream（进程内聚合）对拍"
( cd "$PROD" && go run . -mode replay-pg -n 200000 2>&1 | tee -a "$OUT" )
( cd "$PROD" && go run . -mode replay-redis -n 200000 2>&1 | tee -a "$OUT" )

say "7. observe：只记录不干预（上线首月）"
( cd "$PROD" && go run . -mode observe 2>&1 | tee -a "$OUT" )

say "8. 可退：关掉一条规则，回测里看代价"
( cd "$PROD" && go run . -mode rescore 2>&1 | tee -a "$OUT" )

say "9. 收尾"
redis-cli -p "$REDIS_PORT" SHUTDOWN NOSAVE >/dev/null 2>&1
docker rm -f "$PG_NAME" >/dev/null 2>&1
echo "临时 Redis 与 PostgreSQL 容器已关闭"
echo "完整输出：$OUT"
echo "原理版输出：$OUTP"
