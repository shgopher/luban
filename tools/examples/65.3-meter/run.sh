#!/usr/bin/env bash
# 65.3 示例区一键复现：原理版（纯 Go）+ 生产版（PostgreSQL 16 + Redis 7.4.12）
set -uo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$DIR"
mkdir -p raw

PG=luban653-pg
RDS=luban653-redis
PSQL=(docker exec -i "$PG" psql -U postgres -X -q -At -v ON_ERROR_STOP=1)
PSQL_NOERR=(docker exec -i "$PG" psql -U postgres -X -q -At)
GO=(docker run --rm --network host -v "$DIR:/src" -v /tmp/luban653-gocache:/tmp/gocache -w /src -e GOCACHE=/tmp/gocache golang:1.27.1-bookworm)

echo "[1/9] 启动 PostgreSQL 16 与 Redis 7.4.12 容器"
docker rm -f "$PG" "$RDS" >/dev/null 2>&1 || true
docker run -d --name "$PG" -e POSTGRES_PASSWORD=postgres -e TZ=UTC \
  -p 127.0.0.1:15432:5432 postgres:16-alpine >/dev/null
docker run -d --name "$RDS" -p 127.0.0.1:16382:6379 redis:7.4.12-alpine >/dev/null
for i in $(seq 1 60); do
  docker exec "$PG" pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done
for i in $(seq 1 30); do
  [ "$(docker exec "$RDS" redis-cli ping 2>/dev/null | tr -d '\r')" = "PONG" ] && break
  sleep 1
done

{
  echo "== 远程环境 =="
  uname -a
  grep -E '^(PRETTY_NAME|VERSION_ID)=' /etc/os-release
  echo "nproc=$(nproc)  mem=$(free -m | awk '/Mem:/{print $2}')MB"
  echo "Docker $(docker version --format '{{.Server.Version}}')"
  echo -n "PostgreSQL: "; docker exec "$PG" postgres --version
  echo -n "Redis: "; docker exec "$RDS" redis-server --version
  echo -n "Go: "; "${GO[@]}" bash -c 'go version'
  echo "tested_at=$(date -u +%FT%TZ)"
  echo "gofmt -l principle prod = [$( "${GO[@]}" bash -c 'gofmt -l principle prod' )]"
  "${GO[@]}" bash -c 'go vet ./... && echo go_vet=OK'
} > raw/00-env.txt 2>&1

echo "[2/9] 原理版：计量聚合器"
"${GO[@]}" bash -c 'go run ./principle/meter' > raw/01-principle-meter.txt 2>&1

echo "[3/9] 原理版：并发配额"
"${GO[@]}" bash -c 'go run ./principle/quota' > raw/02-principle-quota.txt 2>&1

echo "[4/9] 生产版：建表 + 正常 9 条事件"
"${PSQL[@]}" < prod/schema.sql || { echo "schema failed"; exit 1; }
"${PSQL[@]}" < prod/seed.sql || { echo "seed failed"; exit 1; }
{
  echo "== 场景：2026-10 账期在 2026-11-04 00:00 封账；封账后已发账单不可改 =="
  echo "对照：2026-10 封账时账单应为 t-001 300 分（3.00 元）、t-002 170 分（1.70 元）"
  echo
  echo "== 事件流（按到达顺序写入 PostgreSQL，唯一键 (tenant_id, event_id)）=="
  printf "%-3s %-6s %-6s %6s  %s\n" "#" "租户" "事件ID" "数量" "处理结果"
  dups=0; late=0; accepted=0; total=0
  while IFS=$'\t' read -r n tenant eid qty occ recv src; do
    [ -z "$n" ] && continue
    if [ "$n" = "6" ]; then
      "${PSQL[@]}" < prod/close.sql
      echo "── 2026-11-04 00:00 封账 2026-10：账单冻结，之后只能写调整单 ──"
    fi
    total=$((total+1))
    msg=$("${PSQL[@]}" -c "SELECT ingest_event('$tenant','$eid','api_calls',$qty,'$occ','$recv','$src')" < /dev/null)
    case "$msg" in
      重复*) dups=$((dups+1));;
      迟到*) late=$((late+1));;
      *) accepted=$((accepted+1));;
    esac
    printf "%-3s %-6s %-6s %6s  %s\n" "$n" "$tenant" "$eid" "$qty" "$msg"
  done < prod/events.tsv
  echo
  echo "== 账期汇总（账单金额 + 调整单净额）=="
  "${PSQL[@]}" -f - < prod/summary.sql
  echo
  echo "统计：输入 $total 条；重复丢弃 $dups 条；迟到 $late 条；计入账期 $accepted 条"
  "${PSQL[@]}" -f - < prod/replay.sql
} > raw/03-prod-normal.txt 2>&1

echo "[5/9] 生产版：失败路径一（重复投递 + 跨租户撞号）"
{
  echo "== 失败路径一：重复投递与跨租户撞号 =="
  "${PSQL[@]}" -f - < prod/duplicate.sql
} > raw/04-prod-duplicate.txt 2>&1

echo "[6/9] 生产版：失败路径二（封账后直接改数）"
{
  echo "== 失败路径二：封账后的迟到事件与直接改数 =="
  "${PSQL_NOERR[@]}" -f - < prod/late.sql
} > raw/05-prod-late-guard.txt 2>&1

echo "[7/9] 生产版：可解释性三步下钻"
{
  echo "== 可解释性：客户问「这 300 次是哪来的」，三步下钻 =="
  "${PSQL[@]}" -f - < prod/explain.sql
} > raw/06-prod-explain.txt 2>&1

echo "[8/9] 生产版：可退（反向调整单）"
{
  echo "== 可退：反向调整单回滚，不改已发账单 =="
  "${PSQL[@]}" -f - < prod/rollback.sql
} > raw/07-prod-rollback.txt 2>&1

{
  echo "== 回滚后再下钻（原账单 300 分不变，两张调整单 +50 / -50）=="
  "${PSQL[@]}" -f - < prod/explain.sql
} > raw/08-prod-explain-after-rollback.txt 2>&1

echo "[9/9] 生产版：Redis 原子预扣、幂等补偿与 fail-closed"
"${GO[@]}" bash -c 'go run ./prod/quota -addr 127.0.0.1:16382' > raw/09-prod-quota.txt 2>&1
{
  echo '$ go run ./prod/quota -addr 127.0.0.1:16399'
  "${GO[@]}" bash -c 'go run ./prod/quota -addr 127.0.0.1:16399'
  echo "RC=$?"
} > raw/10-prod-redis-down.txt 2>&1

echo "完成，原始回显在 raw/"