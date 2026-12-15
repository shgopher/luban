#!/bin/bash
# 9.6 生产版验证：在远程 Ubuntu 上对 luban96-edge 容器跑通四种路径 + 失败路径 + 回滚。
set -u
C=luban96-edge
BASE=http://127.0.0.1:19096
cfg=/root/luban96-verify/conf

say() { printf '\n=== %s ===\n' "$1"; }
req() { curl -sS --noproxy '*' "$@"; }

say '0. 环境'
printf 'nginx: '; docker exec "$C" nginx -v 2>&1
printf 'njs:   '; docker exec "$C" njs -v 2>&1

say '1. 健康检查：边缘本地直接应答'
req "$BASE/health"

say '2. 失败路径 A：签名错误，边缘 401，不回源'
printf 'status: '; req -o /dev/null -w '%{http_code}\n' "$BASE/buy?uid=u123"
req "$BASE/buy?uid=u123"

say '3. 签名正确 + 灰度命中（uid 末位偶数）：边缘本地应答，不回源'
TOK124=679e8f529e3cb3ae32a5597fdb9553db1678facb6376c35f5b8c27f6dc1bf365
req -H "X-Token: $TOK124" "$BASE/buy?uid=u124"

say '4. 签名正确 + 未命中灰度（uid 末位奇数）：边缘判定后回源'
TOK125=2805417a9ab39ace68c60db8e7d43c799aa1e8cb07534904a5bb70a64f045855
req -H "X-Token: $TOK125" "$BASE/buy?uid=u125"

say '5. 未知路径：边缘本地 404'
printf 'status: '; req -o /dev/null -w '%{http_code}\n' "$BASE/nope"
req "$BASE/nope"

say '6. 失败路径 B：错误规则被 nginx -t 挡住（规则版本化 + 先测后推）'
docker cp "$cfg/edge-broken.js" "$C:/etc/nginx/conf.d/edge-broken.js" >/dev/null
# 临时把 js_import 指向坏文件做语法检查
docker exec "$C" sh -c "sed 's|js_import edge from /etc/nginx/conf.d/edge.js|js_import edge from /etc/nginx/conf.d/edge-broken.js|' /etc/nginx/nginx.conf > /etc/nginx/nginx.bad.conf && nginx -t -c /etc/nginx/nginx.bad.conf 2>&1" || true
printf '线上仍在跑旧规则：'; req "$BASE/health"

say '7. 回滚演练：配置错误时切回上一版，restart 后恢复'
docker exec "$C" sh -c "rm -f /etc/nginx/nginx.bad.conf /etc/nginx/conf.d/edge-broken.js" >/dev/null
docker restart "$C" >/dev/null
sleep 1
req "$BASE/health"
req -H "X-Token: $TOK125" "$BASE/buy?uid=u125"
