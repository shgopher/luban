#!/bin/sh
# 8.0 生产版：在 Ubuntu 上用一组 veth 造出真实以太网帧，并抓包验证封装链。
# 只创建本脚本自己的 netns / veth / 进程与文件；不删除远程任何既有内容。
set -eu
DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
RAW="$DIR/../raw"
NS=luban80ns
V0=luban80v0
V1=luban80v1
IP0=10.99.80.1
IP1=10.99.80.2
PORT=18080

echo "== 环境 =="
cat /etc/os-release | head -3
uname -r
go version
tcpdump --version 2>&1 | head -2
curl --version | head -1

if ! ip netns show | grep -qw "$NS"; then
  ip netns add "$NS"
fi
if ! ip link show "$V0" >/dev/null 2>&1; then
  ip link add "$V0" type veth peer name "$V1"
  ip link set "$V1" netns "$NS"
  ip addr add "$IP0/24" dev "$V0"
  ip -n "$NS" addr add "$IP1/24" dev "$V1"
  ip link set "$V0" up
  ip -n "$NS" link set "$V1" up
  ip -n "$NS" link set lo up
fi
echo "== 链路 =="
ip -br link show "$V0"
ip -n "$NS" -br link show "$V1"
ip -br addr show "$V0"
ip -n "$NS" -br addr show "$V1"
ip -n "$NS" route get "$IP0"

go build -o "$DIR/httpserver" "$DIR/server.go"
"$DIR/httpserver" >"$RAW/server.log" 2>&1 &
SERVER_PID=$!
echo "$SERVER_PID" >"$DIR/server.pid"
trap 'kill "$SERVER_PID" 2>/dev/null || true' EXIT
sleep 1

echo "== 正常请求：在 $V0 上抓包（-A 打印载荷里的 HTTP 文本） =="
tcpdump -i "$V0" -nn -e -A -c 8 "tcp port $PORT" >"$RAW/prod-normal.txt" 2>&1 &
TCPDUMP_PID=$!
sleep 1
set +e
ip netns exec "$NS" curl -sS --noproxy '*' -w '\nstatus=%{http_code}\n' "http://$IP0:$PORT/order" >"$RAW/prod-normal-curl.txt" 2>&1
CURL_RC=$?
set -e
wait "$TCPDUMP_PID"
echo "curl_exit=$CURL_RC"
cat "$RAW/prod-normal-curl.txt"
sed -n '1,32p' "$RAW/prod-normal.txt"
echo "== 服务端日志 =="
cat "$RAW/server.log"

echo "== 失败路径一：目的端口没有监听 =="
tcpdump -i "$V0" -nn -e -c 2 "tcp port 18081" >"$RAW/prod-fail-port.txt" 2>&1 &
TCPDUMP_PID=$!
sleep 1
set +e
ip netns exec "$NS" curl -sS --noproxy '*' --connect-timeout 2 "http://$IP0:18081/order" >"$RAW/prod-fail-port-curl.txt" 2>&1
CURL_RC=$?
set -e
wait "$TCPDUMP_PID"
echo "curl_exit=$CURL_RC"
cat "$RAW/prod-fail-port-curl.txt"
cat "$RAW/prod-fail-port.txt"

echo "== 失败路径二：目标 IP 不在同一二层域 =="
tcpdump -i "$V0" -nn -e -c 3 "arp" >"$RAW/prod-fail-arp.txt" 2>&1 &
TCPDUMP_PID=$!
sleep 1
set +e
ip netns exec "$NS" curl -sS --noproxy '*' --connect-timeout 2 "http://10.99.80.9:$PORT/order" >"$RAW/prod-fail-arp-curl.txt" 2>&1
CURL_RC=$?
set -e
wait "$TCPDUMP_PID"
echo "curl_exit=$CURL_RC"
cat "$RAW/prod-fail-arp-curl.txt"
cat "$RAW/prod-fail-arp.txt"

echo "== 可退：停掉自建服务，链路与命名空间保留 =="
kill "$SERVER_PID" 2>/dev/null || true
trap - EXIT
sleep 1
set +e
ip netns exec "$NS" curl -sS --noproxy '*' --connect-timeout 2 "http://$IP0:$PORT/order" >"$RAW/prod-rollback.txt" 2>&1
CURL_RC=$?
set -e
echo "curl_exit=$CURL_RC"
cat "$RAW/prod-rollback.txt"
ip netns show | grep "$NS"
ip -br link show "$V0"
