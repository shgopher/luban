#!/bin/sh
# 在远程 Ubuntu 上跑真实 DNS 委派链 + 缓存 TTL + 负缓存 + SERVFAIL + 回滚演示。
# 只操作本脚本在 /root/luban84-dns/ 内自建的进程与文件，不碰系统 DNS 配置。
set -eu
cd "$(dirname "$0")"

go version
dig -v
uname -sr
grep PRETTY_NAME /etc/os-release

go build -o dns84 .
printf 'www 203.0.113.10 30\napi 203.0.113.11 30\n' > zone.txt
ZONE_FILE="$(pwd)/zone.txt"
export ZONE_FILE
: > run.log

nohup ./dns84 auth  >>run.log 2>&1 &
AUTH=$!
nohup ./dns84 cache >>run.log 2>&1 &
CACHE=$!
cleanup() {
  [ -n "${AUTH:-}" ] && kill "$AUTH" 2>/dev/null || true
  [ -n "${CACHE:-}" ] && kill "$CACHE" 2>/dev/null || true
}
trap cleanup EXIT
sleep 1

echo '=== 1. 真实委派链：dig +trace -4 www.qq.com A ==='
timeout 25 dig +trace -4 www.qq.com A 2>&1 | grep -E '^(\.|com\.|qq\.com\.|www\.qq\.com\.|;; Received)' | head -45

echo '=== 1b. 递归出口与 ECS 网段（8.8.8.8 的 o-o.myaddr 回显） ==='
timeout 10 dig +short TXT o-o.myaddr.l.google.com @8.8.8.8 2>&1 | head -5

ask() {
  echo "--- $1"
  dig @127.0.0.1 -p 15354 "$2" A +noall +answer +comments +time=2 +tries=1
}

echo '=== 2. 权威改 IP，缓存按 TTL 逐步放行 ==='
ask t0 www.luban.test.
sleep 3
ask t3 www.luban.test.
printf 'www 203.0.113.20 30\napi 203.0.113.11 30\n' > zone.txt
sleep 3
ask t6-old www.luban.test.
sleep 25
ask t31-new www.luban.test.

echo '=== 3. NXDOMAIN 负缓存 ==='
dig @127.0.0.1 -p 15354 missing.luban.test. A +noall +answer +authority +comments +time=2 +tries=1
sleep 3
dig @127.0.0.1 -p 15354 missing.luban.test. A +noall +answer +authority +comments +time=2 +tries=1

echo '=== 4. 权威不可达 -> SERVFAIL ==='
kill "$AUTH" 2>/dev/null || true
AUTH=''
sleep 1
dig @127.0.0.1 -p 15354 api.luban.test. A +noall +answer +comments +time=2 +tries=1

echo '=== 5. 回滚：恢复 zone 文件并重启自建进程清缓存 ==='
printf 'www 203.0.113.10 30\napi 203.0.113.11 30\n' > zone.txt
nohup ./dns84 auth >>run.log 2>&1 &
AUTH=$!
kill "$CACHE" 2>/dev/null || true
sleep 1
nohup ./dns84 cache >>run.log 2>&1 &
CACHE=$!
sleep 1
ask rollback www.luban.test.

echo '=== 6. 服务端日志（HIT / MISS / FAIL） ==='
cat run.log

echo '=== 7. 收尾：停自建进程并确认端口释放 ==='
cleanup
AUTH=''
CACHE=''
sleep 1
ss -lunp | grep -E ':15353|:15354' || echo '15353/15354 free'
