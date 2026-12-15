#!/usr/bin/env bash
set -u

BASE=/root/luban83-verify-20261214/8.3-connection-reuse
OUT="$BASE/production/raw"
mkdir -p "$OUT"

{
  echo '# 环境（只读）'
  echo '$ uname -a'; uname -a
  echo '$ sed -n "1,3p" /etc/os-release'; sed -n '1,3p' /etc/os-release
  echo '$ go version'; go version
  echo '$ ss -V'; ss -V
  echo '$ 宿主网络参数（未修改）'
  sysctl net.ipv4.ip_local_port_range net.ipv4.tcp_tw_reuse net.ipv4.tcp_timestamps net.ipv4.tcp_fin_timeout net.ipv4.tcp_max_tw_buckets
} > "$OUT/env.txt" 2>&1

cd "$BASE/principle"
go run . > "$BASE/principle/raw-linux.txt" 2>&1

cd "$BASE/production"
go build -o ./luban83-app .

unshare -n bash <<'EOS' 2>&1 | tee "$OUT/short-exhaust.txt"
set -u
BASE=/root/luban83-verify-20261214/8.3-connection-reuse
OUT="$BASE/production/raw"
ip link set lo up
sysctl -w net.ipv4.ip_local_port_range="40000 40100"
sysctl -w net.ipv4.tcp_tw_reuse=0
sysctl -w net.ipv4.tcp_timestamps=1
ulimit -n 4096

echo '### 隔离命名空间内的参数'
sysctl net.ipv4.ip_local_port_range net.ipv4.tcp_tw_reuse net.ipv4.tcp_timestamps

echo '### 路径 A：短连接 + 只有 101 个临时端口'
"$BASE/production/luban83-app" -mode server -addr 127.0.0.2:18080 > "$OUT/server-short.log" 2>&1 &
SHORT_SERVER=$!
sleep 0.5
set +e
"$BASE/production/luban83-app" -mode short-seq -url http://127.0.0.2:18080 -total 500
CLIENT_RC=$?
set -e
echo "client_exit=$CLIENT_RC"
echo '$ ss -tan state time-wait "( dport = :18080 )" | wc -l'
ss -tan state time-wait '( dport = :18080 )' | tail -n +2 | wc -l
kill "$SHORT_SERVER"
wait "$SHORT_SERVER" 2>/dev/null || true
echo '$ grep -c "^NEW " server-short.log'
grep -c '^NEW ' "$OUT/server-short.log" || true

echo '### 路径 B：同一小端口范围，改用连接池（换目的端口 18081，避免与上一段的 TIME_WAIT 混在一起）'
"$BASE/production/luban83-app" -mode server -addr 127.0.0.2:18081 > "$OUT/server-pool.log" 2>&1 &
POOL_SERVER=$!
sleep 0.5
set +e
"$BASE/production/luban83-app" -mode pool -url http://127.0.0.2:18081 -total 500 -conc 32
POOL_RC=$?
set -e
echo "client_exit=$POOL_RC"
echo '$ ss -tan state time-wait "( dport = :18081 )" | wc -l'
ss -tan state time-wait '( dport = :18081 )' | tail -n +2 | wc -l
kill "$POOL_SERVER"
wait "$POOL_SERVER" 2>/dev/null || true
echo '$ grep -c "^NEW " server-pool.log'
grep -c '^NEW ' "$OUT/server-pool.log" || true
EOS

{
  echo '### 路径 C：突发流量下，池仍用默认每 host 2 条空闲连接（宿主网络，端口充足）'
  "$BASE/production/luban83-app" -mode server -addr 127.0.0.2:18082 > "$OUT/server-bad.log" 2>&1 &
  BAD_SERVER=$!
  sleep 0.5
  set +e
  "$BASE/production/luban83-app" -mode bad-pool -url http://127.0.0.2:18082 -total 640 -conc 32 -waves 20
  BAD_RC=$?
  set -e
  echo "client_exit=$BAD_RC"
  kill "$BAD_SERVER"
  wait "$BAD_SERVER" 2>/dev/null || true
  echo '$ grep -c "^NEW " server-bad.log'
  grep -c '^NEW ' "$OUT/server-bad.log" || true

  echo '### 路径 D：同样突发流量，显式把每 host 空闲连接放到 32'
  "$BASE/production/luban83-app" -mode server -addr 127.0.0.2:18083 > "$OUT/server-burst.log" 2>&1 &
  BURST_SERVER=$!
  sleep 0.5
  set +e
  "$BASE/production/luban83-app" -mode pool-burst -url http://127.0.0.2:18083 -total 640 -conc 32 -waves 20
  BURST_RC=$?
  set -e
  echo "client_exit=$BURST_RC"
  kill "$BURST_SERVER"
  wait "$BURST_SERVER" 2>/dev/null || true
  echo '$ grep -c "^NEW " server-burst.log'
  grep -c '^NEW ' "$OUT/server-burst.log" || true

  echo '### 可退：确认本次在 127.0.0.2 上启动的监听已关闭（127.0.0.1 上的同端口属于其它实验，不算本次）'
  echo '$ ss -lnt | grep "127.0.0.2:1808[23]" | wc -l'
  ss -lnt | grep '127.0.0.2:1808[23]' | wc -l
} 2>&1 | tee "$OUT/pool-and-rollback.txt"

echo "原始回显目录：$OUT"
