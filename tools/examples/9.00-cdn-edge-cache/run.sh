#!/bin/bash
# run.sh —— 在同一台服务器（root）上验证边缘缓存的全部行为
# 用法：bash run.sh ；完整真实回显见 raw.txt
set -euo pipefail

echo "===== 0. 复位：清缓存、清日志、源站内容回 v1 ====="
rm -rf /var/cache/nginx/cdn/*
: > /var/log/nginx/cdn-edge.log
: > /var/log/cdn-origin.log
printf '<html><body>banner v1 - 2026-12-12</body></html>\n' > /var/www/origin/banner.html
printf 'console.log(app v1)\n' > /var/www/origin/app.js

echo "===== 1. 第一次请求 MISS（回源），第二次 HIT ====="
curl -s -D - http://127.0.0.1/banner.html | grep -E '^HTTP|X-Cache|banner'
curl -s -D - http://127.0.0.1/banner.html | grep -E '^HTTP|X-Cache|banner'
echo "-- 此刻源站日志（应只有 1 条 /banner.html：HIT 没有回源） --"
cat /var/log/cdn-origin.log

echo "===== 2. 源站改成 v2：TTL 没到，边缘仍返回旧值 v1（固化） ====="
printf '<html><body>banner v2 - 2026-12-12</body></html>\n' > /var/www/origin/banner.html
curl -s -D - http://127.0.0.1/banner.html | grep -E '^HTTP|X-Cache|banner'

echo "===== 3. 等 11 秒 TTL 过期，才拿到 v2 ====="
sleep 11
curl -s -D - http://127.0.0.1/banner.html | grep -E '^HTTP|X-Cache|banner'

echo "===== 4. 缓存键：不同 query 参数就是不同的键 ====="
curl -s -D - 'http://127.0.0.1/app.js?v=1' | grep -E 'X-Cache'
curl -s -D - 'http://127.0.0.1/app.js?v=2' | grep -E 'X-Cache'
curl -s -D - 'http://127.0.0.1/app.js?v=1' | grep -E 'X-Cache'

echo "===== 5. 失败路径一：URL 被拼随机参数，永远 MISS ====="
for t in 1712345671 1712345672 1712345673; do
  curl -s -D - "http://127.0.0.1/app.js?t=$t" | grep -E 'X-Cache'
done

echo "===== 6. 动态端点 /time：TTL 内两次相同（旧值固化） ====="
curl -s -D - http://127.0.0.1/time | grep -E 'X-Cache|^[0-9]'
curl -s -D - http://127.0.0.1/time | grep -E 'X-Cache|^[0-9]'

echo "===== 7. 刷新：不等 TTL，删缓存文件后立刻拿到新内容 ====="
printf '<html><body>banner v3 - 2026-12-12</body></html>\n' > /var/www/origin/banner.html
rm -rf /var/cache/nginx/cdn/*
curl -s -D - http://127.0.0.1/banner.html | grep -E '^HTTP|X-Cache|banner'
curl -s -D - http://127.0.0.1/banner.html | grep -E 'X-Cache'

echo "===== 8. 失败路径二：源站 no-store，边缘绕过缓存，每次都回源 ====="
curl -s -D - http://127.0.0.1/no-store/terms.html | grep -E '^HTTP|X-Cache'
curl -s -D - http://127.0.0.1/no-store/terms.html | grep -E 'X-Cache'
tail -2 /var/log/nginx/cdn-edge.log

echo "===== 9. 失败路径三：源站挂了，未缓存请求 502，过期副本可兜底(STALE) ====="
systemctl stop cdn-origin
curl -s -D - http://127.0.0.1/uncached.html | grep -E '^HTTP|X-Cache'
sleep 11   # 让 banner 的 TTL 过期，再看兜底
curl -s -D - http://127.0.0.1/banner.html | grep -E '^HTTP|X-Cache|banner'
systemctl start cdn-origin && sleep 1 && systemctl is-active cdn-origin

echo "===== 10. 命中率统计（边缘日志） ====="
: > /var/log/nginx/cdn-edge.log
for i in 1 2 3 4 5 6; do curl -s -o /dev/null http://127.0.0.1/banner.html; done
for i in 1 2 3 4; do curl -s -o /dev/null 'http://127.0.0.1/app.js?v=1'; done
for i in 1 2; do curl -s -o /dev/null "http://127.0.0.1/app.js?t=R$RANDOM$RANDOM"; done
cat /var/log/nginx/cdn-edge.log
total=$(wc -l < /var/log/nginx/cdn-edge.log)
hits=$(grep -cE 'cache:(HIT|STALE)' /var/log/nginx/cdn-edge.log || true)
echo "总请求 $total，命中(HIT/STALE) $hits，命中率 $(awk "BEGIN{printf \"%.0f%%\", $hits/$total*100}")"

echo "===== 11. 退：清缓存、停源站、摘掉边缘配置 ====="
rm -rf /var/cache/nginx/cdn/*
systemctl stop cdn-origin
rm -f /etc/nginx/conf.d/cdn-edge.conf /etc/systemd/system/cdn-origin.service
systemctl daemon-reload && systemctl reload nginx
echo "已退干净（nginx 保留；源站内容在 /var/www/origin，重跑 setup.sh 可再来）"
