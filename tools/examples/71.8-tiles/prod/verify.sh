#!/usr/bin/env bash
# 71.8 生产版验证：nginx 1.26 反向代理缓存 + Go 瓦片源站（golang:1.27.1）
set -euo pipefail
cd "$(dirname "$0")"
NET=luban718-net
ORIGIN=luban718-origin
NGINX=luban718-nginx
BASE=http://127.0.0.1:18081
T1=/tiles/12/3373/1550.png
T2=/tiles/12/3373/1551.png
T3=/tiles/12/3374/1551.png

docker rm -f "$ORIGIN" "$NGINX" >/dev/null 2>&1 || true
docker network rm "$NET" >/dev/null 2>&1 || true
docker network create "$NET" >/dev/null

docker run -d --name "$ORIGIN" --network "$NET" \
  -v "$PWD":/app -w /app -e GOPROXY=off golang:1.27.1-bookworm \
  sh -c "go run ." >/dev/null
docker run -d --name "$NGINX" --network "$NET" -p 127.0.0.1:18081:8080 \
  -v "$PWD/nginx.conf":/etc/nginx/nginx.conf:ro nginx:1.26-alpine >/dev/null

for i in $(seq 1 60); do
  if curl -sf "$BASE/healthz" >/dev/null 2>&1 && curl -sf "$BASE/stats" >/dev/null 2>&1; then break; fi
  sleep 0.5
done

echo "=== 0) 版本 ==="
docker exec "$ORIGIN" go version
docker exec "$NGINX" nginx -v 2>&1

echo "=== 1) 首次请求瓦片 z=12 x=3373 y=1550（MISS，回源生成） ==="
curl -sS -D /tmp/t1.h -o /tmp/t1.png "$BASE$T1"
grep -iE "^HTTP/|X-Cache-Status|Content-Type|ETag|Cache-Control|X-Map-Approval-No" /tmp/t1.h | tr -d '\r'
echo "body_bytes=$(wc -c < /tmp/t1.png | tr -d ' ') png_magic=$(od -An -tx1 -N8 /tmp/t1.png | tr -d ' \n')"

echo "=== 2) 第二次请求同一瓦片（HIT，不回源） ==="
curl -sS -D /tmp/t2.h -o /tmp/t2.png "$BASE$T1"
grep -iE "^HTTP/|X-Cache-Status" /tmp/t2.h | tr -d '\r'
echo "stats_after_two=$(curl -sS "$BASE/stats")"

echo "=== 3) 条件请求 If-None-Match → 304 ==="
ETAG=$(grep -i '^ETag:' /tmp/t1.h | awk -F': ' '{print $2}' | tr -d '\r')
echo "etag=$ETAG"
curl -sS -o /dev/null -D - -H "If-None-Match: $ETAG" "$BASE$T1" | grep -iE "^HTTP/|X-Cache-Status" | tr -d '\r'

echo "=== 4) 缓存击穿保护：新瓦片 T2 并发 10 个请求（proxy_cache_lock） ==="
seq 1 10 | xargs -P10 -I{} curl -s -o /dev/null "$BASE$T2"
echo "stats_after_10_concurrent=$(curl -sS "$BASE/stats")"

echo "=== 5) 源站宕机：已缓存瓦片仍 HIT（use_stale），未缓存瓦片报错 ==="
echo "stats_before_stop=$(curl -sS "$BASE/stats")"
docker stop "$ORIGIN" >/dev/null
curl -sS -o /dev/null -D - "$BASE$T1" | grep -iE "^HTTP/|X-Cache-Status" | tr -d '\r'
echo "--- 未缓存 T3 请求（无缓存可兜底，返回 5xx，502/504 视上游超时）："
curl -sS -o /dev/null -w "http_code=%{http_code}\n" "$BASE$T3" || true

echo "=== 6) 源站恢复后，新瓦片重新回源并缓存 ==="
docker start "$ORIGIN" >/dev/null
for i in $(seq 1 40); do
  if docker exec "$NGINX" true && curl -sf "$BASE/stats" >/dev/null 2>&1; then break; fi
  sleep 0.5
done
curl -sS -o /dev/null -D - "$BASE$T3" | grep -iE "^HTTP/|X-Cache-Status" | tr -d '\r'
curl -sS -o /dev/null -D - "$BASE$T3" | grep -iE "^HTTP/|X-Cache-Status" | tr -d '\r'

echo "=== 7) 可退开关：?nocache=1 绕过缓存（BYPASS，用于紧急刷新/回滚） ==="
curl -sS -o /dev/null -D - "$BASE$T1?nocache=1" | grep -iE "^HTTP/|X-Cache-Status" | tr -d '\r'

echo "=== 8) 矢量瓦片（简化版 JSON，extent=4096） ==="
curl -sS "$BASE/tiles/12/3373/1550.json" | head -c 400; echo

echo "=== 9) 非法瓦片坐标 → 404 明确错误 ==="
curl -sS -o /tmp/bad.json -w "http_code=%{http_code}\n" "$BASE/tiles/12/9999/1550.png"
cat /tmp/bad.json; echo

echo "=== 10) 重启后源站计数（T3 新瓦片 + BYPASS 刷新 T1 + JSON 矢量瓦片 = 3 次回源） ==="
curl -sS "$BASE/stats"

docker rm -f "$ORIGIN" "$NGINX" >/dev/null
docker network rm "$NET" >/dev/null
rm -f /tmp/t1.h /tmp/t1.png /tmp/t2.h /tmp/t2.png /tmp/bad.json