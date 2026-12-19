#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
C="curl --noproxy '*' -sS --max-time 10 -D /tmp/cache_h.txt -o /tmp/cache_b.txt"
req() { # req <label> <url> [curl extra...]
  local label="$1" url="$2"; shift 2
  $C "$@" "$url" >/dev/null
  local st; st=$(grep -i '^x-cache-status:' /tmp/cache_h.txt | tr -d '\r' | awk '{print $2}')
  local body; body=$(head -c 80 /tmp/cache_b.txt | tr '\n' ' ')
  printf '%-38s status=%-10s body=%s\n' "$label" "$st" "$body"
}
B=http://127.0.0.1:8080
echo "=== 1) 基本缓存：相同 URL 第一次 MISS，第二次 HIT ==="
req "GET /data?x=1 (第 1 次)" "$B/data?x=1"
req "GET /data?x=1 (第 2 次)" "$B/data?x=1"
echo "=== 2) cache key 含 query string：不同参数是不同缓存对象 ==="
req "GET /data?x=2" "$B/data?x=2"
echo "=== 3) proxy_cache_bypass：带 X-Bypass 头绕过缓存直连后端 ==="
req "GET /data?x=1 X-Bypass: 1" "$B/data?x=1" -H 'X-Bypass: 1'
echo "=== 4) 后端响应 Cache-Control: no-store：默认不缓存 ==="
req "GET /no-store (第 1 次)" "$B/no-store"
req "GET /no-store (第 2 次)" "$B/no-store"
echo "=== 5) 默认配置下的 Authorization 缓存陷阱 ==="
req "GET /auth Authorization=Bearer alice" "$B/auth" -H 'Authorization: Bearer alice'
req "GET /auth 无 Authorization（从缓存拿）" "$B/auth"
echo "=== 6) proxy_cache_bypass + proxy_no_cache \$http_authorization 修复 ==="
req "GET /sensitive/auth (alice)" "$B/sensitive/auth" -H 'Authorization: Bearer alice'
req "GET /sensitive/auth (bob)" "$B/sensitive/auth" -H 'Authorization: Bearer bob'
req "GET /sensitive/auth (匿名)" "$B/sensitive/auth"
echo "=== 7) 并发回源：proxy_cache_lock on，8 个并发请求同时 MISS /slow（后端限速约 3s） ==="
rm -f /tmp/lock_results.txt
for i in $(seq 1 8); do
  ( curl --noproxy '*' -sS --max-time 10 -D - -o /dev/null "$B/slow?lock=1" | grep -i '^x-cache-status:' | tr -d '\r' | awk '{print $2}' >> /tmp/lock_results.txt ) &
done
wait
echo "8 个并发请求的 X-Cache-Status："; sort /tmp/lock_results.txt | uniq -c
echo "--- 后端访问日志统计（截至此刻）---"
docker logs backend47 2>&1 | grep 'HTTP/1.1"' | awk '{print $7}' | sort | uniq -c
echo "=== 8) 匿名 /sensitive/auth 第二次 HIT（未登录可缓存） ==="
req "GET /sensitive/auth 匿名第 2 次" "$B/sensitive/auth"
echo "=== 9) 后端宕机 + 缓存过期：proxy_cache_use_stale 返回 STALE ==="
req "GET /data?x=3 预热" "$B/data?x=3"
sleep 4
docker stop backend47 >/dev/null
req "后端停止后、缓存已过期 GET /data?x=3" "$B/data?x=3"
docker start backend47 >/dev/null
