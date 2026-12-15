#!/usr/bin/env bash
# 生产版取证：只在远程 Ubuntu 上发包与读取状态，不改 MTU、不改防火墙、不装软件。
# 所有临时文件写在自建目录 /root/luban817-verify-20261215/，不删除远程既有内容。
set -u
D=/root/luban817-verify-20261215
mkdir -p "$D"

echo "=== ENV ==="
date -u '+utc=%Y-%m-%dT%H:%M:%SZ'
uname -a
go version
ip -4 addr show dev ens17 | grep ' inet '
ip link show dev ens17 | grep ' mtu '

echo "=== A. ECHO REQUEST/REPLY (loopback) ==="
ping -c 2 -n 127.0.0.1

echo "=== B. ECHO REQUEST/REPLY (remote, real RTT) ==="
ping -c 1 -W 2 -n 223.5.5.5

echo "=== C. TTL walk by mtr ==="
timeout 12 mtr -r -c 1 -n -w 223.5.5.5 | sed -n '1,21p'

echo "=== C2. TTL walk by tracepath ==="
timeout 12 tracepath -n -m 5 223.5.5.5

echo "=== D. DF probe: payload 1472 (total 1500) ==="
ping -M do -s 1472 -c 1 -W 2 223.5.5.5

echo "=== D2. DF probe: payload 1473 (total 1501) ==="
ping -M do -s 1473 -c 1 -W 2 223.5.5.5

echo "=== E. tcpdump on lo ==="
timeout 6 tcpdump -i lo -nn -c 4 'icmp' > "$D/tcpdump.txt" 2>&1 &
CAP=$!
sleep 1
ping -c 2 -n 127.0.0.1 >/dev/null 2>&1
wait "$CAP" || true
cat "$D/tcpdump.txt"

echo "=== F. no ICMP reply (TEST-NET-1) ==="
ping -c 1 -W 1 -n 192.0.2.1

echo "=== F2. TCP probe on a real service port ==="
nc -zv -w 2 189.24.91.75 22 2>&1

echo "=== G. rollback check: configuration untouched ==="
ip link show dev ens17 | grep ' mtu '
iptables -S INPUT 2>&1 | sed -n '1,5p'
echo "=== DONE ==="
