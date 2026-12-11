#!/usr/bin/env bash
# 两件事，都要真跑：
#   A. 「代理 idle 75s > 上游 keepalive 60s」到底会不会留死连接（要等 65 秒）
#   B. 上游挂起时，GET 会被换机、POST 不会（各 5 秒）
set -uo pipefail
cd "$(dirname "$0")"

CURL=(curl -sS --noproxy "*" --cacert nginx/certs/fullchain.pem --resolve api.example.com:443:127.0.0.1)
BASE=https://api.example.com
stamp() { date +%H:%M:%S; }
use_conf() {
  docker cp "$1" rp-nginx:/etc/nginx/nginx.conf >/dev/null
  docker exec rp-nginx nginx -t 2>&1 | tail -1
  docker exec rp-nginx kill -HUP 1 2>/dev/null
  sleep 1
}

echo "=========== A. 死连接窗口：代理 75s > 上游 60s ==========="
use_conf nginx/nginx-deadconn.conf
echo "  t0 先打一次，让连接池里留下长连接（$(stamp)）"
"${CURL[@]}" -o /dev/null -w '  GET status=%{http_code}\n' "$BASE/api/echo"
echo "  等 65 秒：上游已在第 60 秒关闭空闲连接（$(stamp)）"
sleep 65
echo "  第 66 秒再打：看它是复用死连接还是新建（$(stamp)）"
"${CURL[@]}" -o /dev/null -w '  GET status=%{http_code} time=%{time_total}s\n' "$BASE/api/echo"
grep -h '"GET /api/echo' logs/access.log | tail -1 | grep -o 'rt=[^ ]*\|urt=[^ ]*' | sed 's/^/  /'
echo "  结论：urt 很小 = 新建连接，nginx 把优雅关闭的池内连接摘掉了；若这里出现 502，"
echo "        说明关闭信号没到代理（静默丢包 / 强杀 / 中间设备）。"

echo "=========== B. 上游挂起：GET 换机，POST 不换机 ==========="
use_conf nginx/nginx-two.conf   # 双上游、proxy_read_timeout 5s
for i in 1 2; do "${CURL[@]}" -o /dev/null "$BASE/api/echo"; done   # 预热，两台各留一条连接
docker exec rp-upstream2 sh -c 'kill -STOP $(cat /tmp/up.pid)'
echo "  已冻结 upstream2（$(stamp)），并发 4 GET + 4 POST"
seq 1 4 | xargs -P 4 -I{} "${CURL[@]}" -o /dev/null -w '  GET  status=%{http_code} time=%{time_total}s\n' "$BASE/api/echo"
seq 1 4 | xargs -P 4 -I{} "${CURL[@]}" -o /dev/null -w '  POST status=%{http_code} time=%{time_total}s\n' -X POST -d 'order=42' "$BASE/api/echo"
echo "  --- access log：ua 有两个地址 = 换过机 ---"
grep -h '"GET /api/echo' logs/access.log | tail -4 | grep -o 'urt=[^ ]*\|ua=[^ ]*\|us=[^ ]*' | paste - - - | sed 's/^/  GET  /'
grep -h '"POST /api/echo' logs/access.log | tail -4 | grep -o 'urt=[^ ]*\|ua=[^ ]*\|us=[^ ]*' | paste - - - | sed 's/^/  POST /'
echo "  --- error.log ---"
grep -h "timed out" logs/error.log | tail -2 | cut -c1-190 | sed 's/^/  /'
docker exec rp-upstream2 sh -c 'kill -CONT $(cat /tmp/up.pid)'
echo "  已解冻 upstream2"

use_conf nginx/nginx.conf
