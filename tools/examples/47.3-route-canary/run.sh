#!/usr/bin/env bash
# 47.3 路由与灰度的生产版验证脚本
# 前置：docker 可用；本脚本自己拉起 1 个 nginx:1.27-alpine + 2 个 http-echo:1.0.0
# 用法：bash run.sh
set -u
cd "$(dirname "$0")"
NET=canary-net
PORT=18080

say() { printf '\n### %s\n' "$*"; }

up() {
  docker network inspect "$NET" >/dev/null 2>&1 || docker network create --subnet 172.28.0.0/24 "$NET" >/dev/null
  docker rm -f canary-v1 canary-v2 canary-nginx >/dev/null 2>&1
  cp conf/nginx.conf.base conf/nginx.conf   # 每次从 10% 基线开始，保证可重复
  docker run -d --name canary-v1 --network "$NET" --ip 172.28.0.11 \
    hashicorp/http-echo:1.0.0 -text=v1-stable -listen=:5678 >/dev/null
  docker run -d --name canary-v2 --network "$NET" --ip 172.28.0.12 \
    hashicorp/http-echo:1.0.0 -text=v2-canary -listen=:5678 >/dev/null
  docker run -d --name canary-nginx --network "$NET" -p "$PORT":8080 \
    -v "$PWD/conf:/etc/nginx:ro" nginx:1.27-alpine >/dev/null
  sleep 2
}

ratio() {  # 200 个 uid 的分流结果
  for i in $(seq 1 200); do
    curl -s -H "Cookie: uid=user-$i" "http://127.0.0.1:$PORT/api/version"
  done | sort | uniq -c
}

set_pct() {  # $1 = 百分比
  sed -i.bak -E "s/^(        )[0-9]+%     canary;/\1$1%     canary;/" conf/nginx.conf
  docker exec canary-nginx nginx -t 2>&1 | tail -1
  docker exec canary-nginx nginx -s reload 2>&1 | tail -1
  sleep 1
}

up

say "粘性：同一个 uid 连打 10 次"
for _ in $(seq 1 10); do curl -s -H 'Cookie: uid=user-7' "http://127.0.0.1:$PORT/api/version"; done | sort | uniq -c

say "10% 时的 200 用户分布"
ratio
for i in $(seq 1 200); do
  v=$(curl -s -H "Cookie: uid=user-$i" "http://127.0.0.1:$PORT/api/version")
  [ "$v" = "v2-canary" ] && echo "user-$i"
done > /tmp/canary10.txt
echo "canary 名单已存 /tmp/canary10.txt（$(wc -l < /tmp/canary10.txt | tr -d ' ') 人）"

say "10% -> 25%：只改 split_clients 百分比"
set_pct 25
ratio
keep=0; lost=0
for u in $(cat /tmp/canary10.txt); do
  v=$(curl -s -H "Cookie: uid=$u" "http://127.0.0.1:$PORT/api/version")
  if [ "$v" = "v2-canary" ]; then keep=$((keep+1)); else lost=$((lost+1)); fi
done
echo "原 22 人中仍在灰度：${keep}，被切回旧版：${lost}"

say "回滚：map 的 canary 桶改指 api_stable"
sed -i.bak -E 's/^(        canary  )api_canary;/\1api_stable;/' conf/nginx.conf
docker exec canary-nginx nginx -t 2>&1 | tail -1
docker exec canary-nginx nginx -s reload 2>&1 | tail -1
sleep 1
ratio

say "失败路径 A：只停掉 canary 实例，灰度用户错误、稳定用户不受影响"
sed -i.bak -E 's/^(        canary  )api_stable;/\1api_canary;/' conf/nginx.conf
docker exec canary-nginx nginx -s reload 2>&1 | tail -1
sleep 1
docker stop canary-v2 >/dev/null
echo -n "灰度用户 user-7  : "; curl -s -o /dev/null -w '%{http_code}\n' -H 'Cookie: uid=user-7' "http://127.0.0.1:$PORT/api/version"
echo -n "稳定用户 user-1  : "; curl -s -o /dev/null -w '%{http_code}\n' -H 'Cookie: uid=user-1' "http://127.0.0.1:$PORT/api/version"

say "失败路径 B：手改配置漏了个括号，nginx -t 拒绝，旧配置继续服务"
cp conf/nginx.conf /tmp/nginx.good
head_bad() { sed -e '$d' conf/nginx.conf > /tmp/nginx.bad && cp /tmp/nginx.bad conf/nginx.conf; }
head_bad
docker exec canary-nginx nginx -t 2>&1 | tail -2
docker exec canary-nginx nginx -s reload 2>&1 | tail -2
cp /tmp/nginx.good conf/nginx.conf
echo -n "坏配置期间请求是否仍正常："; curl -s -o /dev/null -w '%{http_code}\n' -H 'Cookie: uid=user-1' "http://127.0.0.1:$PORT/api/version"

say "收尾"
docker start canary-v2 >/dev/null
set_pct 10
ratio
