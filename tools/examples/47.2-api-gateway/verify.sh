#!/usr/bin/env bash
# 按正文顺序复跑一次，输出用于正文与 README 的原始结果。
# 前置：docker compose up -d；bash apisix/setup.sh；本机有 go、curl。
set -uo pipefail
cd "$(dirname "$0")"
B1=http://127.0.0.1:9080
B2=http://127.0.0.1:9081
K=http://127.0.0.1:8000
E=http://127.0.0.1:10000
ADMIN=http://127.0.0.1:9180
ADMIN_KEY=edd1c9f034335f136f87ad84b625c8f1

echo "## 版本"
curl -sI "$B1/api/order/1" | awk -F': ' 'tolower($1)=="server"{print "APISIX", $2}' | tr -d '\r'
curl -s http://127.0.0.1:8001/ | python3 -c 'import sys,json;print("Kong",json.load(sys.stdin).get("version"))' 2>/dev/null || true
curl -s http://127.0.0.1:9901/server_info | python3 -c 'import sys,json;print("Envoy",json.load(sys.stdin)["version"])' 2>/dev/null || true

eval "$(go run ./token)"

echo
echo "## 一、APISIX 单实例：401 / 200 / 429"
curl -s -o /tmp/47.2-a1 -w 'no-token     %{http_code}  ' "$B1/api/order/1"; cat /tmp/47.2-a1; echo
curl -s -o /tmp/47.2-a2 -w 'expired      %{http_code}  ' -H "Authorization: Bearer $EXPIRED" "$B1/api/order/1"; cat /tmp/47.2-a2; echo
for i in 1 2 3; do curl -s -o /tmp/47.2-a3 -w "valid[$i]     %{http_code}\n" -H "Authorization: Bearer $VALID" "$B1/api/order/1"; done
echo -n 'upstream sees: '; cat /tmp/47.2-a3; echo
curl -s -o /tmp/47.2-a4 -w '4th          %{http_code}\n' -H "Authorization: Bearer $VALID" "$B1/api/order/1"
echo '429 headers:'; curl -si -H "Authorization: Bearer $VALID" "$B1/api/order/1" | grep -iE '^(HTTP|X-RateLimit|Retry-After)'

echo
echo "## 二、APISIX 单实例：超时 504（上游 sleep 2s，网关 read 1s）"
curl -s -o /dev/null -w 'slow         %{http_code}  total=%{time_total}s\n' -H "Authorization: Bearer $VALID" "$B1/api/slow"

echo
echo "## 三、APISIX 单实例：熔断（连续 500 → 503）"
for i in 1 2 3 4; do curl -s -o /tmp/47.2-a5 -w "fail[$i]     %{http_code}\n" -H "Authorization: Bearer $VALID" "$B1/breaker/fail"; done
echo -n '4th body: '; cat /tmp/47.2-a5; echo

echo
echo "## 四、两副本 + 本地计数：bob 的配额变成 3 × 2"
for i in 1 2 3; do curl -s -o /dev/null -w "9080         %{http_code}\n" -H "Authorization: Bearer $BOB_VALID" "$B1/api/order/1"; done
for i in 1 2 3; do curl -s -o /dev/null -w "9081         %{http_code}\n" -H "Authorization: Bearer $BOB_VALID" "$B2/api/order/1"; done
echo -n '7th (9080)   '; curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $BOB_VALID" "$B1/api/order/1"

echo
echo "## 五、两副本 + Redis 计数：alice 的配额仍是 3"
for i in 1 2 3; do curl -s -o /tmp/47.2-s$i -w "shared ($i)   %{http_code}\n" -H "Authorization: Bearer $VALID" "$B1/api/shared/1"; done
echo -n '4th (9081)   '; curl -s -o /tmp/47.2-s4 -w '%{http_code}\n' -H "Authorization: Bearer $VALID" "$B2/api/shared/1"; cat /tmp/47.2-s4; echo

echo
echo "## 六、Kong：401 / 200 / 429 / 504"
curl -s -o /tmp/47.2-k1 -w 'no-key       %{http_code}\n' "$K/api/order/1"
for i in 1 2 3; do curl -s -o /tmp/47.2-k2 -w "valid[$i]     %{http_code}\n" -H 'apikey: alice-key' "$K/api/order/1"; done
curl -s -o /tmp/47.2-k3 -w '4th          %{http_code}\n' -H 'apikey: alice-key' "$K/api/order/1"
echo '429 headers:'; curl -si -H 'apikey: alice-key' "$K/api/order/1" | grep -iE '^(HTTP|X-RateLimit|Retry-After)'
curl -s -o /dev/null -w 'slow         %{http_code}  total=%{time_total}s\n' -H 'apikey: alice-key' "$K/api/slow"

echo
echo "## 七、Envoy：401 / 429"
curl -s -o /tmp/47.2-e1 -w 'no-token     %{http_code}  ' "$E/api/order/1"; cat /tmp/47.2-e1; echo
echo 'burst 100:'
seq 1 100 | xargs -P 20 -I{} curl -s -o /dev/null -w '%{http_code}\n' "$E/api/public" | sort | uniq -c
curl -s http://127.0.0.1:9901/stats | grep -E 'public_limiter\.http_local_rate_limit\.(enforced|ok|rate_limited)'
