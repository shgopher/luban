#!/usr/bin/env bash
# 在远程 Ubuntu 上复跑三次握手、队列溢出与失败路径。只写自建目录，只杀自建进程。
set -u
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
RAW="$ROOT/production/raw"
mkdir -p "$RAW" "$ROOT/bin"

{
  echo "== 环境 =="
  hostname
  grep -E '^(PRETTY_NAME|VERSION_ID)=' /etc/os-release
  uname -r
  go version
  ss --version 2>&1 | head -1
  tcpdump --version 2>&1 | head -1
  echo "== 只读的 sysctl 当前值 =="
  sysctl net.ipv4.tcp_syn_retries net.ipv4.tcp_syncookies net.core.somaxconn net.ipv4.tcp_max_syn_backlog
} > "$RAW/env.txt" 2>&1

echo "== 原理版：确定性账 ==" | tee "$RAW/principle.txt"
(cd "$ROOT/principle" && go run .) >> "$RAW/principle.txt" 2>&1

echo "== 回环计时：远程 Ubuntu ==" | tee "$RAW/timing-remote.txt"
(cd "$ROOT/timing" && go run .) >> "$RAW/timing-remote.txt" 2>&1

(
  cd "$ROOT/production" || exit 1
  go build -o "$ROOT/bin/echo" echo.go &&
  go build -o "$ROOT/bin/smallq" smallq.go &&
  go build -o "$ROOT/bin/dial" dial.go
) || { echo "build failed"; exit 1; }

# 1. 抓三次握手（端口避开历史遗留的 docker-proxy 监听）
P1=48081
"$ROOT/bin/echo" -port "$P1" -dur 12 > "$RAW/echo.log" 2>&1 &
ECHO_PID=$!
sleep 1
timeout 8 tcpdump -i lo -nn -S "tcp port $P1" -c 8 > "$RAW/handshake.txt" 2>&1 &
TCP_PID=$!
sleep 1
"$ROOT/bin/dial" once "127.0.0.1:$P1" > "$RAW/handshake-client.txt" 2>&1
wait "$TCP_PID" 2>/dev/null || true
kill "$ECHO_PID" 2>/dev/null || true

# 2. accept 队列溢出（应用不 accept）
P2=48082
"$ROOT/bin/smallq" -port "$P2" -hold 12 > "$RAW/smallq.log" 2>&1 &
SQ_PID=$!
sleep 1
{
  echo "== before =="
  nstat -az TcpExtListenOverflows TcpExtListenDrops
  echo "== ss -lnt during =="
  ss -lnt "( sport = :$P2 )"
} > "$RAW/queue-before.txt" 2>&1
"$ROOT/bin/dial" flood "127.0.0.1:$P2" 20 > "$RAW/queue-flood.txt" 2>&1
ss -lnt "( sport = :$P2 )" > "$RAW/queue-ss-during.txt" 2>&1
{
  echo "== after =="
  nstat -az TcpExtListenOverflows TcpExtListenDrops
} > "$RAW/queue-after.txt" 2>&1
wait "$SQ_PID" 2>/dev/null || true

# 3. SYN 重传（不可路由地址，不改任何 sysctl）
{
  echo "== before =="
  nstat -az TcpExtTCPSynRetrans
} > "$RAW/syn-nstat-before.txt" 2>&1
"$ROOT/bin/dial" syn > "$RAW/syn-client.txt" 2>&1
{
  echo "== after =="
  nstat -az TcpExtTCPSynRetrans
} > "$RAW/syn-nstat-after.txt" 2>&1

# 4. 两条失败路径：端口无监听的 RST 与 UDP 端口不可达
"$ROOT/bin/dial" refused > "$RAW/refused.txt" 2>&1
"$ROOT/bin/dial" udp > "$RAW/udp.txt" 2>&1

# 5. 连接状态计数（只读）
{
  echo "== ss -tan state counts =="
  printf 'time-wait=%s\n' "$(ss -tan state time-wait | wc -l)"
  printf 'close-wait=%s\n' "$(ss -tan state close-wait | wc -l)"
  printf 'established=%s\n' "$(ss -tan state established | wc -l)"
} > "$RAW/state-counts.txt" 2>&1

echo "== 原始输出已写入 $RAW =="
