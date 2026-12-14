#!/usr/bin/env bash
# 25.6 生产版：真实 Redis 7.4.1 上的七个 case。
set -u
BIN=${BIN:-./luban256-prod}
if [ ! -x "$BIN" ]; then
  go build -o "$BIN" .
fi

run() {
  echo "\$ $BIN $*"
  "$BIN" "$@" 2>&1
  echo "  rc=$?"
}

echo '$ redis-cli -p 56386 info server | grep redis_version'
redis-cli -p 56386 info server --raw 2>/dev/null | grep '^redis_version:' || docker exec luban256-redis redis-cli info server --raw | grep '^redis_version:'
run -mode seed
run -mode dry
run -mode merge
run -mode wrongtype
run -mode down
run -mode restore
echo "\$ $BIN -mode merge (restore 之后)"
run -mode merge
