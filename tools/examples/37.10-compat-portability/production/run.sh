#!/bin/bash
set -eu
cd "$(dirname "$0")"
/opt/homebrew/bin/go build -o /tmp/luban-37.10-server ./server
/opt/homebrew/bin/go build -o /tmp/luban-37.10-client ./client
PORT=18081 ENABLE_V2=1 /tmp/luban-37.10-server >/tmp/luban-37.10-server.log 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null || true' EXIT
for i in 1 2 3 4 5 6 7 8 9 10; do curl -sS http://127.0.0.1:18081/v1/order >/dev/null 2>/dev/null && break; sleep 0.2; done

echo "== 1. v1 老客户端照常可用，带 Deprecation / Sunset =="
curl -sS -D - http://127.0.0.1:18081/v1/order | sed -n '1,8p'
echo
echo "== 2. v2 返回新增 currency 字段 =="
curl -sS http://127.0.0.1:18081/v2/order; echo
echo "== 3. 严格客户端读 v2：未知字段导致解码失败（真实失败路径）=="
/tmp/luban-37.10-client http://127.0.0.1:18081/v2/order
echo "== 4. 不存在的版本：404 =="
curl -sS -o /dev/null -w 'v3 status=%{http_code}\n' http://127.0.0.1:18081/v3/order

echo "== 5. 回退 v2：ENABLE_V2=0 重启后，v2 下线、v1 仍可用 =="
kill $PID; wait $PID 2>/dev/null || true
PORT=18081 ENABLE_V2=0 /tmp/luban-37.10-server >/tmp/luban-37.10-server.log 2>&1 &
PID=$!
for i in 1 2 3 4 5 6 7 8 9 10; do curl -sS http://127.0.0.1:18081/v1/order >/dev/null 2>/dev/null && break; sleep 0.2; done
curl -sS -i http://127.0.0.1:18081/v2/order | sed -n '1,8p'
echo
curl -sS http://127.0.0.1:18081/v1/order; echo
kill $PID 2>/dev/null || true
rm -f /tmp/luban-37.10-server /tmp/luban-37.10-client /tmp/luban-37.10-server.log
