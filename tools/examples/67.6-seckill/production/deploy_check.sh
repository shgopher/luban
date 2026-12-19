#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
NET=luban676-net
REDIS=luban676-redis
MYSQL=luban676-mysql
PASS=luban676

rcli() { docker exec "$REDIS" redis-cli --raw "$@"; }
mcli() { docker exec -e MYSQL_PWD="$PASS" -i "$MYSQL" mysql -uroot -N -B seckill "$@"; }

echo "=== 0 environment ==="
docker --version
echo "host kernel: $(uname -sr)"
echo "images: redis:8.10.2 mysql:8.4.3"

echo "=== 1 ensure containers ==="
if ! docker network ls --format '{{.Name}}' | grep -q "^$NET$"; then
  docker network create "$NET" >/dev/null
fi
if ! docker exec "$REDIS" redis-cli --raw PING 2>/dev/null | grep -q PONG; then
  docker rm -f "$REDIS" >/dev/null 2>&1 || true
  docker run -d --name "$REDIS" --network "$NET" redis:8.10.2 \
    redis-server --save '' --appendonly no >/dev/null
fi
if ! docker exec -e MYSQL_PWD="$PASS" "$MYSQL" mysql -uroot -e "SELECT 1" >/dev/null 2>&1; then
  docker rm -f "$MYSQL" >/dev/null 2>&1 || true
  docker run -d --name "$MYSQL" --network "$NET" \
    -e MYSQL_ROOT_PASSWORD="$PASS" -e MYSQL_DATABASE=seckill \
    mysql:8.4.3 --innodb-buffer-pool-size=64M >/dev/null
  for i in $(seq 1 180); do
    if docker exec -e MYSQL_PWD="$PASS" "$MYSQL" mysql -uroot -e "SELECT 1" >/dev/null 2>&1; then
      break
    fi
    sleep 2
  done
fi
if ! docker exec -e MYSQL_PWD="$PASS" "$MYSQL" mysql -uroot -e "SELECT 1" >/dev/null 2>&1; then
  echo "mysql not ready after 360s" >&2
  exit 1
fi
echo "redis-server: $(docker exec "$REDIS" redis-server --version)"
echo "mysql: $(docker exec "$MYSQL" mysql --version)"
# 每次从空数据开始：Redis 清空，MySQL 重建 seckill 库
rcli FLUSHALL >/dev/null
docker exec -e MYSQL_PWD="$PASS" -i "$MYSQL" mysql -uroot -e "DROP DATABASE IF EXISTS seckill; CREATE DATABASE seckill;"
mcli < "$here/schema.sql"

echo "=== 2 SCRIPT LOAD ==="
docker cp "$here/seckill.lua" "$REDIS:/tmp/seckill.lua" >/dev/null
docker cp "$here/token.lua" "$REDIS:/tmp/token.lua" >/dev/null
SHA=$(docker exec "$REDIS" sh -c 'redis-cli --raw SCRIPT LOAD "$(cat /tmp/seckill.lua)"')
TSHA=$(docker exec "$REDIS" sh -c 'redis-cli --raw SCRIPT LOAD "$(cat /tmp/token.lua)"')
echo "seckill.lua sha1=$SHA"
echo "token.lua sha1=$TSHA"

echo "=== 3 200 concurrent buyers, stock=100, limit=1 ==="
rcli SET stock:sku-100 100 >/dev/null
export REDIS SHA
seq 1 200 | xargs -P 40 -I{} sh -c 'docker exec "$REDIS" redis-cli --raw EVALSHA "$SHA" 2 stock:sku-100 limit:act1:u{} 1 1 300' > /tmp/luban676-results.txt
awk 'BEGIN{s=0;f=0;l=0} /^-1$/{f++} /^-2$/{l++} /^[0-9]+$/{s++} END{printf "success=%d soldout=%d overlimit=%d total=%d\n", s, f, l, NR}' /tmp/luban676-results.txt
echo "stock:sku-100=$(rcli GET stock:sku-100)"
echo "limit:act1:u1=$(rcli GET limit:act1:u1) ttl=$(rcli TTL limit:act1:u1)"

echo "=== 4 limit purchase: u1 already bought 1 ==="
rcli SET stock:sku-100 10 >/dev/null
echo "u1 replay => $(rcli EVALSHA "$SHA" 2 stock:sku-100 limit:act1:u1 1 1 300) (expect -2 over limit)"
echo "u201 new user => $(rcli EVALSHA "$SHA" 2 stock:sku-100 limit:act1:u201 1 1 300) (expect 9)"

echo "=== 5 one-time token under 20 concurrent replays ==="
rcli SET seckill:token:act1:u300 abc123 EX 300 >/dev/null
export TSHA
seq 1 20 | xargs -P 20 -I{} sh -c 'docker exec "$REDIS" redis-cli --raw EVALSHA "$TSHA" 1 seckill:token:act1:u300' > /tmp/luban676-token.txt
awk 'BEGIN{ok=0;no=0} /^1$/{ok++} /^0$/{no++} END{printf "token_ok=%d token_rejected=%d total=%d\n", ok, no, NR}' /tmp/luban676-token.txt
echo "token exists after=$(rcli EXISTS seckill:token:act1:u300)"

echo "=== 6 MySQL conditional update and affected rows ==="
echo "-- sku-zero stock=0: statement succeeds, affected rows=0, blind insert makes a phantom order"
mcli <<'SQL'
UPDATE stock SET stock=stock-1 WHERE sku='sku-zero' AND stock>=1;
SET @aff := ROW_COUNT();
SELECT CONCAT('affected_zero=', @aff);
INSERT INTO orders(user_id, sku, token) VALUES('u-wrong', 'sku-zero', 'tok-wrong');
SELECT CONCAT('phantom_orders=', COUNT(*)) FROM orders WHERE sku='sku-zero';
SQL
echo "-- correct path: insert only when affected rows=1"
mcli <<'SQL'
UPDATE stock SET stock=stock-1 WHERE sku='sku-zero' AND stock>=1;
SET @aff := ROW_COUNT();
INSERT INTO orders(user_id, sku, token)
SELECT 'u-right', 'sku-zero', 'tok-right' FROM DUAL WHERE @aff = 1;
SELECT CONCAT('zero_affected=', @aff, ' zero_inserted=', ROW_COUNT());
UPDATE stock SET stock=stock-1 WHERE sku='sku-one' AND stock>=1;
SET @aff := ROW_COUNT();
INSERT INTO orders(user_id, sku, token)
SELECT 'u-ok', 'sku-one', 'tok-ok' FROM DUAL WHERE @aff = 1;
SELECT CONCAT('one_affected=', @aff, ' one_inserted=', ROW_COUNT());
SELECT CONCAT('sku-one_stock=', stock) FROM stock WHERE sku='sku-one';
SQL

echo "=== 7 pre-deduct ok but DB persist lost -> sold shortage, then timeout release ==="
rcli SET stock:sku-timeout 5 >/dev/null
for i in 1 2 3 4 5; do
  rcli EVALSHA "$SHA" 2 stock:sku-timeout limit:act2:u$i 1 1 300 >/dev/null
done
echo "after reserve: redis_stock=$(rcli GET stock:sku-timeout) mysql_stock=$(mcli -e "SELECT stock FROM stock WHERE sku='sku-timeout'")"
for i in 1 2 4 5; do
  mcli -e "UPDATE stock SET stock=stock-1 WHERE sku='sku-timeout' AND stock>=1; INSERT INTO orders(user_id, sku, token) VALUES('u$i', 'sku-timeout', 'tok-timeout-$i')" >/dev/null
done
echo "after partial persist(skip u3): redis_stock=$(rcli GET stock:sku-timeout) mysql_stock=$(mcli -e "SELECT stock FROM stock WHERE sku='sku-timeout'") orders=$(mcli -e "SELECT COUNT(*) FROM orders WHERE sku='sku-timeout'")"
rcli INCRBY stock:sku-timeout 1 >/dev/null
echo "after timeout release: redis_stock=$(rcli GET stock:sku-timeout) mysql_stock=$(mcli -e "SELECT stock FROM stock WHERE sku='sku-timeout'")"

echo "=== 8 rollback switch ==="
switch_check() {
  sw=$(rcli GET seckill:switch:sku-100)
  if [ "$sw" = "degrade" ]; then
    echo "switch=$sw gate=reject(当前人数过多，请稍后再试)"
  else
    echo "switch=$sw gate=allow"
  fi
}
rcli SET seckill:switch:sku-100 normal >/dev/null
switch_check
rcli SET seckill:switch:sku-100 degrade >/dev/null
switch_check
rcli SET seckill:switch:sku-100 normal >/dev/null
switch_check

echo "=== 9 SCRIPT FLUSH -> NOSCRIPT -> EVAL fallback ==="
rcli SCRIPT FLUSH >/dev/null
set +e
nos=$(rcli EVALSHA "$SHA" 2 stock:sku-100 limit:act3:u1 1 1 300 2>&1)
set -e
echo "EVALSHA after flush => $(echo "$nos" | head -1)"
echo "EVAL fallback => $(docker exec "$REDIS" sh -c 'redis-cli --raw EVAL "$(cat /tmp/seckill.lua)" 2 stock:sku-100 limit:act3:u1 1 1 300')"
NEWSHA=$(docker exec "$REDIS" sh -c 'redis-cli --raw SCRIPT LOAD "$(cat /tmp/seckill.lua)"')
echo "reloaded sha1=$NEWSHA"

echo "=== 10 done ==="