#!/usr/bin/env bash
# 47.1 反向代理 · 可复现验证脚本
#   bash verify.sh            跑全部（不含 deadconn.sh 的两个 65 秒窗口）
#   bash verify.sh reuse|tls|headers|429|413|sse|stat|reload|balancer|tight|down
set -uo pipefail
cd "$(dirname "$0")"

CACERT=nginx/certs/fullchain.pem
BASE=https://api.example.com
CURL=(curl -sS --noproxy "*" --cacert "$CACERT" --resolve api.example.com:443:127.0.0.1)
step="${1:-all}"

use_conf() { # 换配置 → 校验 → reload（容器里 pid 文件在 reload 后可能为空，所以直接给 master 发 HUP）
  docker cp "$1" rp-nginx:/etc/nginx/nginx.conf >/dev/null
  docker exec rp-nginx nginx -t 2>&1 | tail -1
  docker exec rp-nginx kill -HUP 1 2>/dev/null
  sleep 1
}

t_reuse() {
  echo "### 上游长连接：连续 6 次请求，看上游视角的 (conn, seq)"
  for i in $(seq 1 6); do
    echo -n "  第 $i 次  "
    "${CURL[@]}" "$BASE/api/echo" |
      python3 -c "import json,sys;d=json.load(sys.stdin);print('conn=%s seq=%s remote=%s'%(d['conn'],d['seq'],d['remote']))"
  done
  echo "  对照：换短连接配置后，conn 每次递增、seq 永远是 1"
  use_conf nginx/nginx-nokeepalive.conf
  for i in $(seq 1 4); do
    echo -n "  短连接第 $i 次  "
    "${CURL[@]}" "$BASE/api/echo" |
      python3 -c "import json,sys;d=json.load(sys.stdin);print('conn=%s seq=%s'%(d['conn'],d['seq']))"
  done
  use_conf nginx/nginx.conf
}

t_tls() {
  echo "### 一次请求拆四段（新连接）"
  "${CURL[@]}" -o /dev/null -w '  dns=%{time_namelookup}s tcp=%{time_connect}s tls=%{time_appconnect}s ttfb=%{time_starttransfer}s total=%{time_total}s\n' \
    "$BASE/api/echo"
  echo "### 同一条连接上连打 3 次（-w 每个 URL 打一行）"
  "${CURL[@]}" -o /dev/null -o /dev/null -o /dev/null \
    -w '  tcp=%{time_connect}s tls=%{time_appconnect}s ttfb=%{time_starttransfer}s\n' \
    "$BASE/api/echo" "$BASE/api/echo" "$BASE/api/echo"
}

t_headers() {
  echo "### ① 直连上游，带一个假 XFF 与 hop-by-hop 头"
  curl -sS --noproxy "*" http://127.0.0.1:9001/api/echo \
    -H 'X-Forwarded-For: 1.2.3.4' -H 'TE: trailers' -H 'Keep-Alive: timeout=5' |
    python3 -c "import json,sys;d=json.load(sys.stdin);[print('   %-11s=%r'%(k,d[k])) for k in ('remote','xff','connection','te')]"
  echo "### ② 经过原理版代理（:8080），同一组头"
  curl -sS --noproxy "*" http://127.0.0.1:8080/api/echo \
    -H 'X-Forwarded-For: 1.2.3.4' -H 'TE: trailers' -H 'Keep-Alive: timeout=5' |
    python3 -c "import json,sys;d=json.load(sys.stdin);[print('   %-11s=%r'%(k,d[k])) for k in ('remote','xff','connection','te')]"
}

t_429() {
  echo "### 限流：40 个并发请求，rate=10r/s + burst=20"
  seq 1 40 | xargs -P 10 -I{} "${CURL[@]}" -o /dev/null -w '%{http_code}\n' "$BASE/api/echo" |
    sort | uniq -c | awk '{printf "  %s × %s\n", $1, $2}'
  grep -h "limiting requests" logs/error.log | tail -1 | cut -c1-160 | sed 's/^/  /'
}

t_413() {
  echo "### 体积上限：client_max_body_size 1m，上传 2MB"
  head -c 2097152 /dev/zero > /tmp/2mb.bin
  "${CURL[@]}" -o /dev/null -w '  status=%{http_code}\n' -X POST --data-binary @/tmp/2mb.bin "$BASE/api/upload"
  grep -h "too large body" logs/error.log | tail -1 | cut -c1-160 | sed 's/^/  /'
}

t_sse() {
  sleep 3 # 上一轮可能把限流 zone 打满
  echo "### 缓冲开：/api/streambuf（命中 /api/），每条事件到达时间"
  "${CURL[@]}" -N "$BASE/api/streambuf" | python3 -u -c "
import sys,time
t0=time.time()
for line in sys.stdin:
    s=line.strip()
    if s.startswith('data:'): print('  %.3fs %s'%(time.time()-t0,s))
"
  echo "### 缓冲关 + gzip off：/api/stream/sse（命中 /api/stream/）"
  "${CURL[@]}" -N "$BASE/api/stream/sse" | python3 -u -c "
import sys,time
t0=time.time()
for line in sys.stdin:
    s=line.strip()
    if s.startswith('data:'): print('  %.3fs %s'%(time.time()-t0,s))
"
  echo "### 同一个 location 打开 gzip 之后（nginx-gzip.conf）"
  use_conf nginx/nginx-gzip.conf
  "${CURL[@]}" -N --compressed -H 'Accept-Encoding: gzip' "$BASE/api/streambuf" | python3 -u -c "
import sys,time
t0=time.time()
for line in sys.stdin:
    s=line.strip()
    if s.startswith('data:'): print('  %.3fs %s'%(time.time()-t0,s))
"
  use_conf nginx/nginx.conf
}

t_stat() {
  echo "### 连接花在哪：连打 30 次之后的 ESTAB 与 TIME_WAIT"
  for i in $(seq 1 30); do "${CURL[@]}" -o /dev/null "$BASE/api/echo"; done
  docker exec rp-nginx sh -c "ss -tn state established '( dport = :9001 )' | tail -n +2 | wc -l" | sed 's/^/  到上游 ESTAB: /'
  docker exec rp-nginx ss -s | grep TCP | sed 's/^/  /'
  echo "  --- stub_status ---"
  docker exec rp-nginx sh -c "wget -qO- http://127.0.0.1:8080/nginx_status" | sed 's/^/  /'
}

t_reload() {
  W() { docker exec rp-nginx sh -c 'ps aux | grep -c "[n]ginx: worker process"'; }
  echo "### reload 的代价：长连接会把老 worker 钉住"
  echo "  reload 前 worker 数: $(W)"
  for i in 1 2 3 4 5 6; do "${CURL[@]}" -N "$BASE/api/stream/sse" -o /dev/null & done
  sleep 0.3
  docker exec rp-nginx kill -HUP 1
  sleep 0.3
  echo "  reload 后 0.3 秒（6 条流牵着老 worker）: $(W)"
  sleep 3
  echo "  流结束后: $(W)"
  wait
}

t_tight() {
  echo "### 504：proxy_read_timeout 1s，上游睡 3s"
  use_conf nginx/nginx-tight.conf
  "${CURL[@]}" -o /dev/null -w '  status=%{http_code} total=%{time_total}s\n' "$BASE/api/slow"
  grep -h "timed out" logs/error.log | tail -1 | cut -c1-200 | sed 's/^/  /'
  use_conf nginx/nginx.conf
}

t_down() {
  echo "### 502 与 504 同时出现：停掉两台上游容器，再打 12 个请求"
  docker stop rp-upstream rp-upstream2 >/dev/null 2>&1
  sleep 1
  seq 1 12 | xargs -P 6 -I{} "${CURL[@]}" -o /dev/null -w '%{http_code}\n' "$BASE/api/echo" |
    sort | uniq -c | awk '{printf "  %s × %s\n", $1, $2}'
  echo "  --- 两个阶段的日志（前：建连超时；后：全被摘掉） ---"
  grep -h "timed out.*while connecting" logs/error.log | tail -1 | cut -c1-170 | sed 's/^/  /'
  grep -h "no live upstreams" logs/error.log | tail -1 | cut -c1-170 | sed 's/^/  /'
  echo "  --- 恢复上游（等 max_fails 的 10s 窗口过去） ---"
  docker start rp-upstream rp-upstream2 >/dev/null 2>&1
  sleep 12
  "${CURL[@]}" -o /dev/null -w "  恢复后 status=%{http_code}\n" "$BASE/api/echo"
}

t_balancer() {
  echo "### 原理版：负载均衡仿真"
  ( cd balancer && go run . )
}

case "$step" in
  reuse) t_reuse ;;
  tls) t_tls ;;
  headers) t_headers ;;
  429) t_429 ;;
  413) t_413 ;;
  sse) t_sse ;;
  stat) t_stat ;;
  reload) t_reload ;;
  balancer) t_balancer ;;
  tight) t_tight ;;
  down) t_down ;;
  *) t_reuse; t_tls; t_headers; t_429; t_413; t_sse; t_stat; t_tight ;;
esac
