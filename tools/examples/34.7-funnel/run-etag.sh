#!/bin/sh
# 在 tools/examples/34.7-funnel 下执行：先 go run ./etag304，再跑本脚本。
set -e
B=http://127.0.0.1:8080

echo "=== ① 第一次请求静态文件：200 + 一年 max-age + ETag ==="
curl -si "$B/app-8f3a2c.js" | grep -iE '^(HTTP|Cache-Control|Etag)'

echo
echo "=== ② 拿着 ETag 再问一次：304，没有 body ==="
ETAG=$(curl -si "$B/app-8f3a2c.js" | grep -i '^etag:' | cut -d' ' -f2- | tr -d '\r')
curl -si -H "If-None-Match: $ETAG" "$B/app-8f3a2c.js"

echo
echo "=== ③ 动态接口：no-cache，每次都要问，但可以只回 304 ==="
STOCK=$(curl -si "$B/api/stock" | grep -i '^etag:' | cut -d' ' -f2- | tr -d '\r')
curl -si -H "If-None-Match: $STOCK" "$B/api/stock"

echo
echo "=== ④ 计数：304 把 body 省掉了，请求数一次没少 ==="
curl -s "$B/stats"
