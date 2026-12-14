#!/usr/bin/env bash
# 只在本机回环起服务、结束时只结束自己启动的 PID，不删任何已有文件。
set -u
unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY all_proxy 2>/dev/null || true
export NO_PROXY=127.0.0.1,localhost
export no_proxy=127.0.0.1,localhost

ADDR="127.0.0.1:18081"
OUT="${OUT:-/dev/stdout}"
cd "$(dirname "$0")"

BIN="/tmp/luban158-server.$$"
go build -o "$BIN" server.go || exit 1
"$BIN" >"$OUT.listen" 2>&1 &
PID=$!
cleanup() { kill "$PID" 2>/dev/null; wait "$PID" 2>/dev/null; rm -f "$BIN"; }
trap cleanup EXIT

for i in $(seq 1 15); do
  curl -s --noproxy '*' "http://$ADDR/snapshot" >/dev/null 2>&1 && break
  sleep 0.1
done

curlq() { curl -s --noproxy '*' -w ' http=%{http_code}' "http://$ADDR$1"; echo; }

{
echo "=== baseline snapshot ==="
curl -s --noproxy '*' "http://$ADDR/snapshot"; echo
echo "=== 1. deadlock: 互等 channel, 300ms context 可退 ==="
curlq /deadlock
echo "=== 2. mailbox: 无界邮箱 60 条生产 / 3 条消费 ==="
curlq /mailbox
echo "=== 3. leak: 每请求一个永久 goroutine (n=200) ==="
curlq /leak
echo "=== 4. bounded: 有界槽位 + 200ms 撤销 ==="
curlq /occupy
curlq /bounded
curlq /release
curlq /bounded
echo "=== final snapshot ==="
curl -s --noproxy '*' "http://$ADDR/snapshot"; echo
} >"$OUT" 2>&1
