#!/bin/sh
# 本地 KV 实测：docker run -d --name luban4415-redis -p 16379:6379 redis:7.4-alpine redis-server --save '' --appendonly no
C=luban4415-redis
r() {
  echo "\$ redis-cli $*"
  docker exec "$C" redis-cli "$@"
  echo
}

r SET order:o4 'u2|i3'
r GET order:o4
r SET order:o1 'u1|i1'
r SET order:o2 'u1|i2'
r SET order:o3 'u2|i1'
r SET user:u1 '{"orders":["i1","i2"]}'
r KEYS '*'
r SCAN 0 MATCH 'order:*' COUNT 10
r GET order:o404
r TYPE order:o404
r HGET user:u1 orders
r SET session:t1 u1 EX 60
r TTL session:t1
r DEL order:o4
r TYPE order:o4
