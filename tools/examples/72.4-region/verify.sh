#!/usr/bin/env bash
# 72.4 多地域部署与就近接入：两层演示的一键复现
# 依赖：docker、go；Linux 或 macOS 均可（端口用本机 28281–28283 / 28290）
# 跑法：bash verify.sh
set -u

cd "$(dirname "$0")"
mkdir -p raw bin
OUT="raw/l-nginx-prod.txt"
CT="luban724-nginx"
BIN="bin/backends"

start_region() { nohup "./$BIN" "$1" "$2" >"raw/backend-$2.log" 2>&1 & }
stop_region() { pkill -f "$BIN $1" >/dev/null 2>&1; }

cleanup() {
  stop_region 28281; stop_region 28282; stop_region 28283
  docker rm -f "$CT" >/dev/null 2>&1
}
trap cleanup EXIT

req() { # req <XFF>
  printf "XFF=%-16s -> " "$1"
  curl -s -o /tmp/luban724-body -w "status=%{http_code} " -H "X-Forwarded-For: $1" http://127.0.0.1:28290/ || true
  cat /tmp/luban724-body 2>/dev/null || echo
}

{
  echo "# $(date -u +%FT%TZ) $(uname -sr)"
  echo
  echo "## 原理版：最长前缀匹配（不需要任何组件）"
  ( cd code/principle && go run main.go )
  echo
  echo "## 准备：三个区域入口 + nginx 1.26"
  mkdir -p bin
  ( cd code/backends && go build -o "../../$BIN" main.go )
  stop_region 28281; stop_region 28282; stop_region 28283; sleep 1
  start_region 28281 cn-north; start_region 28282 cn-east; start_region 28283 global; sleep 1
  docker rm -f "$CT" >/dev/null 2>&1
  docker run -d --name "$CT" --network host alpine:3.20 sleep 3600 >/dev/null
  docker exec "$CT" apk add --no-cache nginx >/dev/null 2>&1
  docker cp nginx.conf "$CT":/etc/nginx/nginx.conf
  echo
  echo "## 1 nginx -t"
  docker exec "$CT" nginx -t
  docker exec "$CT" nginx; sleep 1
  echo
  echo "## 2 四个已知网段 + 三个未知名（fail-open）"
  for ip in 1.2.3.4 5.6.7.8 8.8.8.8 114.114.114.114 10.0.0.5 172.16.3.9 203.0.113.7; do req "$ip"; done
  echo
  echo "## 3 日志：geo 判成什么，up 实际转到哪"
  docker exec "$CT" tail -n 7 /var/log/nginx/access.log
  echo
  echo "## 4 失败路径一：cn-north 后端挂了"
  stop_region 28281; sleep 1
  for _ in 1 2 3; do req 1.2.3.4; done
  docker exec "$CT" tail -n 4 /var/log/nginx/access.log
  echo
  echo "## 5 失败路径二：global 是单成员 upstream，挂了没有 backup 可退"
  start_region 28281 cn-north; sleep 1
  stop_region 28283; sleep 1
  req 8.8.8.8
  req 1.2.3.4
  docker exec "$CT" tail -n 3 /var/log/nginx/access.log
  echo
  echo "## 6 可退：把两条区域线路都指回 global，一条配置关掉就近"
  start_region 28283 global; sleep 1
  docker cp nginx-rollback.conf "$CT":/etc/nginx/nginx.conf
  docker exec "$CT" nginx -t
  docker exec "$CT" nginx -s reload; sleep 1
  for ip in 1.2.3.4 5.6.7.8 8.8.8.8; do req "$ip"; done
  echo
  echo "## 7 换回正常配置，确认就近恢复"
  docker cp nginx.conf "$CT":/etc/nginx/nginx.conf
  docker exec "$CT" nginx -t
  docker exec "$CT" nginx -s reload; sleep 1
  for ip in 1.2.3.4 5.6.7.8; do req "$ip"; done
} 2>&1 | tee "$OUT"