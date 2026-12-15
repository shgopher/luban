#!/bin/bash
# 远程演练脚本：Ubuntu 24.04.1 LTS / Go 1.24.5 / curl 8.5.0，仅监听 127.0.0.1。
BASE=http://127.0.0.1:18080
echo "===ENV==="
echo "OS: $(. /etc/os-release; echo "$PRETTY_NAME")"
echo "kernel: $(uname -r)"
go version
curl --version | head -1
echo "===KERNEL_KNOBS==="
sysctl net.ipv4.tcp_syncookies net.core.somaxconn net.ipv4.tcp_max_syn_backlog
echo "===NSTAT==="
nstat -az | grep -E 'TcpExtSyncookies|TcpExtListenOverflows|TcpExtListenDrops' || true
echo "===START==="
DDOS_ADDR=127.0.0.1:18080 DDOS_QUOTA=20 DDOS_IP_LIMIT=2 DDOS_WINDOW_SEC=60 DDOS_WHITELIST_KEY=drill-2026 ./server >server.log 2>&1 &
PID=$!
curl --noproxy '*' -s --retry 10 --retry-connrefused --retry-delay 1 -o /dev/null -w "health=%{http_code}\n" "$BASE/healthz"
echo "pid=$PID"
echo "===A_PER_IP_ROTATION（5 个不同 IP 打到按 IP 限流的接口）==="
for i in 1 2 3 4 5; do
  curl --noproxy '*' -s -o /dev/null -w '%{http_code}\n' -H "X-Forwarded-For: 198.51.100.$i" "$BASE/api/search-perip"
done | sort | uniq -c
echo "===B_PER_IP_SAME（同一个 IP 连打 5 次）==="
for i in 1 2 3 4 5; do
  curl --noproxy '*' -s -o /dev/null -w '%{http_code}\n' -H "X-Forwarded-For: 203.0.113.7" "$BASE/api/search-perip"
done | sort | uniq -c
echo "===C_INTERFACE_QUOTA（25 次轮换 IP 打到接口配额）==="
for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25; do
  curl --noproxy '*' -s -o /dev/null -w '%{http_code}\n' -H "X-Forwarded-For: 198.51.100.$i" "$BASE/api/search"
done | sort | uniq -c
echo "===D_WHITELIST_RECOVERY（配额耗尽后带白名单键）==="
for i in 1 2 3; do
  curl --noproxy '*' -s -o /dev/null -w '%{http_code}\n' -H "X-Forwarded-For: 198.51.100.100" -H "X-Whitelist-Key: drill-2026" "$BASE/api/search"
done | sort | uniq -c
echo "===E_429_HEADERS==="
curl --noproxy '*' -sS -D - -o /dev/null -H "X-Forwarded-For: 198.51.100.200" "$BASE/api/search" | head -8
echo "===F_STATS==="
curl --noproxy '*' -s "$BASE/stats"
echo
echo "===G_SERVER_LOG_TAIL==="
tail -12 server.log
echo "===H_STOP==="
kill -TERM "$PID"
wait "$PID"
echo "stopped pid=$PID"
echo "===I_CONNECTION_REFUSED（服务停止后再请求）==="
curl --noproxy '*' -sS -o /dev/null -w 'http_code=%{http_code}\n' "$BASE/healthz" 2>&1
echo "curl_exit=$?"
echo "===J_BAD_CONFIG==="
DDOS_QUOTA=abc ./server 2>&1
echo "exit=$?"
