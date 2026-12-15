#!/usr/bin/env bash
# 在远程 Ubuntu 服务器上跑：bash run.sh
# 前置：已有容器 luban91-edge（见 README.md），映射端口 19091
set -u
BASE=http://127.0.0.1:19091

status() {
  curl -s -o /dev/null -D - "$1" | grep -i '^x-cache-status' | tr -d '\r' | awk '{print $2}'
}

echo "=== 步骤 1：反例，整串 query 入键。6 个不同 utm，预期全 MISS ==="
for i in 1 2 3 4 5 6; do
  printf 'raw  utm=a%s -> %s\n' "$i" "$(status "$BASE/raw/asset?utm_source=a$i")"
done

echo
echo "=== 步骤 2：正例，只保留 id。6 个不同 utm，预期第一次 MISS、其余 HIT ==="
for i in 1 2 3 4 5 6; do
  printf 'norm utm=a%s -> %s\n' "$i" "$(status "$BASE/norm/asset?utm_source=a$i")"
done

echo
echo "=== 步骤 3：id 真正入键。同 id 第二次 HIT，换 id 再 MISS ==="
for q in "id=7&utm_source=a" "id=7&utm_source=b" "id=8&utm_source=a" "id=7&utm_source=c"; do
  printf 'norm %-24s -> %s\n' "$q" "$(status "$BASE/norm/asset?$q")"
done

echo
echo "=== 步骤 4：失败路径，源站 private，两次都 MISS ==="
for i in 1 2; do
  printf 'private #%s -> %s\n' "$i" "$(status "$BASE/private/asset?id=7")"
done

echo
echo "=== 步骤 5：可退演练，把键换回全参数再换回归一化 ==="
docker exec luban91-edge sh -c 'cp /etc/nginx/nginx.conf /tmp/nginx.norm.conf; sed "s|\$uri?\$norm_query|\$uri\$is_args\$args|g" /tmp/nginx.norm.conf > /etc/nginx/nginx.conf; nginx -s reload' >/dev/null 2>&1
sleep 1
printf 'rollback-to-raw #1 -> %s\n' "$(status "$BASE/norm/asset?utm_source=rb1")"
printf 'rollback-to-raw #2 -> %s\n' "$(status "$BASE/norm/asset?utm_source=rb2")"
docker exec luban91-edge sh -c 'cp /tmp/nginx.norm.conf /etc/nginx/nginx.conf; nginx -s reload' >/dev/null 2>&1
sleep 1
printf 'restored #3      -> %s\n' "$(status "$BASE/norm/asset?utm_source=rb3")"
printf 'restored #4      -> %s\n' "$(status "$BASE/norm/asset?utm_source=rb4")"
