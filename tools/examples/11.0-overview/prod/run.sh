#!/bin/sh
# 一次跑完：三条坏配置 → 好配置五条判定 → 参数失败 → 停掉自己启动的服务。
# 不删除任何文件；服务只起停本脚本启动的进程，配置保持原样。

set -u
BASE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
BIN="$BASE/server"
URL="http://127.0.0.1:18096"

go build -o "$BIN" "$BASE/main.go"

echo "== 失败路径：坏配置必须拒绝启动 =="
for c in wild observe loose; do
  "$BIN" -config "$BASE/config.$c.env"
  echo "$c exit=$?"
done

echo "== 好路径：五个判定 =="
"$BIN" -config "$BASE/config.good.env" > "$BASE/server.log" 2>&1 &
PID=$!
sleep 1
curl --noproxy '*' -s "$URL/health"
curl --noproxy '*' -s "$URL/path/sched?workers=16&requests=1000"
curl --noproxy '*' -s "$URL/path/sched?workers=1000&requests=1000"
curl --noproxy '*' -s "$URL/path/mem?free=600&request=400&cache=900&min=256"
curl --noproxy '*' -s "$URL/path/mem?free=400&request=400&cache=50&min=256"
curl --noproxy '*' -s "$URL/path/io?n=3&size=12"
curl --noproxy '*' -s "$URL/path/io?path=sendfile&n=3&size=12"
curl --noproxy '*' -s "$URL/path/io?path=sendfile%2BSG&n=3&size=12"
curl --noproxy '*' -s "$URL/path/irq?us=40&wa=10&si=6"
curl --noproxy '*' -s "$URL/path/net?total=10"

echo "== 失败路径：查询参数非法 =="
curl --noproxy '*' -s "$URL/path/sched?workers=0" -w 'status=%{http_code}\n'

echo "== 回退：停掉自己启动的服务 =="
curl --noproxy '*' -s "$URL/shutdown"
wait "$PID" 2>/dev/null
sleep 1
curl --noproxy '*' -s "$URL/health" > /dev/null 2>&1
echo "curl after stop exit=$?"
