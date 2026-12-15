#!/bin/bash
# 在远程 Ubuntu 24.04.1 上复现「入口故障先看症状」的三个信号。
# 只写自建目录 /root/luban813-verify-20261214/，只 kill 本脚本启动的进程。
# 端口 48013–48015 为本脚本专用，避开其它实验占用的 180xx/280xx。
set -u
D=/root/luban813-verify-20261214/production
RAW=$D/raw
mkdir -p "$RAW"
cd "$D" || exit 1
[ -x ./probe ] || go build -o ./probe . || exit 1

# 1. 版本与环境（只读）
{
  grep -m1 PRETTY /etc/os-release
  uname -r
  go version
  echo "somaxconn=$(cat /proc/sys/net/core/somaxconn) syncookies=$(cat /proc/sys/net/ipv4/tcp_syncookies)"
  echo "ulimit -Sn=$(ulimit -Sn) -Hn=$(ulimit -Hn)"
  printf 'conntrack count=%s max=%s\n' "$(cat /proc/sys/net/netfilter/nf_conntrack_count)" "$(cat /proc/sys/net/netfilter/nf_conntrack_max)"
} > "$RAW/env.txt"

# 2. 健康基线：backlog 深 + accept 开着，40 并发全部成功
{
  ./probe -mode server -addr 127.0.0.2:48013 -backlog 256 -accept=true > srv_ok.log 2>&1 &
  P=$!; sleep 1
  echo "listen: $(cat srv_ok.log)"
  ./probe -mode flood -addr 127.0.0.2:48013 -n 40 -timeout-ms 800
  kill $P 2>/dev/null; wait $P 2>/dev/null
} > "$RAW/healthy.txt"

# 3. 症状：backlog=1 且不 accept —— CPU 0%，但 38/40 建连超时
{
  echo "BEFORE: $(nstat -az TcpExtListenOverflows 2>/dev/null | grep TcpExt)"
  ./probe -mode server -addr 127.0.0.2:48014 -backlog 1 -accept=false > srv_stuck.log 2>&1 &
  P=$!; sleep 1
  echo "listen: $(cat srv_stuck.log)"
  echo "ss: $(ss -lnt '( sport = :48014 )' | tail -n +2)"
  echo "server cpu: $(ps -o pid,time,pcpu -p $P | tail -n +2)"
  ./probe -mode flood -addr 127.0.0.2:48014 -n 40 -timeout-ms 800
  echo "ss after: $(ss -lnt '( sport = :48014 )' | tail -n +2)"
  echo "AFTER: $(nstat -az TcpExtListenOverflows 2>/dev/null | grep TcpExt)"
  kill $P 2>/dev/null; wait $P 2>/dev/null
  echo "rollback holders on 48014: $(ss -lnt '( sport = :48014 )' | tail -n +2 | wc -l)"
} > "$RAW/symptom.txt"

# 3b. backlog 梯度：不 accept，只改队列深度，看成功数随深度线性上涨
{
  echo "===backlog gradient (accept=false, 40 concurrent)==="
  for b in 1 4 16 64; do
    port=$((48600+b))
    ./probe -mode server -addr 127.0.0.2:$port -backlog $b -accept=false >/dev/null 2>&1 &
    P=$!; sleep 0.5
    printf "backlog=%-3s " $b
    ./probe -mode flood -addr 127.0.0.2:$port -n 40 -timeout-ms 600 | head -1
    kill $P 2>/dev/null; wait $P 2>/dev/null
  done
  echo "===nstat full readout==="
  nstat -az TcpExtListenOverflows TcpExtTCPReqQFullDrop TcpExtSyncookiesSent TcpExtListenDrops 2>/dev/null | grep TcpExt
} > "$RAW/backlog-gradient.txt"

# 4. fd 打满：ulimit -n 32 时第 28 个文件 EMFILE；默认 1024 时 64 个全开
{
  echo "--- ulimit -n 32 ---"
  ( ulimit -n 32; ./probe -mode files -file-limit 64 -file-dir /tmp/luban813-files32 )
  echo "--- default ulimit -n $(ulimit -Sn) ---"
  ./probe -mode files -file-limit 64 -file-dir /tmp/luban813-filesdefault
} > "$RAW/fd-limit.txt"

echo "raw 已写入 $RAW"
for f in "$RAW"/*.txt; do echo "===== $f ====="; cat "$f"; done
