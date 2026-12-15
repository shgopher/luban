#!/bin/bash
# 生产版复跑脚本：在用户提供的 Ubuntu 24.04.1 服务器的网络命名空间 luban111ns 内执行。
# 只在本脚本自建的 netns 内增删 qdisc / iptables 规则，不碰宿主默认命名空间。
set -u
NS=luban111ns
R() { ip netns exec "$NS" bash -c "$1"; }

echo "=== ENV ==="
. /etc/os-release; echo "$PRETTY_NAME"
uname -r
tc -V
iptables --version
tcpdump --version 2>&1 | head -2
go version
echo "netns: $(ip netns list | tr '\n' ' ')"

echo "=== BASE: listen queue (nc backlog=1) ==="
timeout 3 ip netns exec "$NS" nc -l -p 9098 >/dev/null 2>&1 &
sleep 0.5
R 'ss -lnt | grep 9098'
wait 2>/dev/null || true

echo "=== BASE: softnet / nstat ==="
R 'head -1 /proc/net/softnet_stat'
R 'nstat -az TcpExtListenOverflows TcpExtListenDrops TcpExtTCPBacklogDrop UdpRcvbufErrors'

echo "=== PATH 1: qdisc netem loss ==="
R 'tc qdisc show dev lo'
R 'tc qdisc add dev lo root netem loss 30%'; echo "add_exit=$?"
R 'tc qdisc show dev lo'
R 'ping -c 20 -i 0.05 127.0.0.1 | tail -3'
R 'tc -s qdisc show dev lo | head -3'
R 'ip -s link show lo | tail -4'
echo "-- bad config: add twice --"
R 'tc qdisc add dev lo root netem loss 30%'; echo "dup_exit=$?"
echo "-- rollback --"
R 'tc qdisc del dev lo root'; echo "del_exit=$?"
R 'tc qdisc show dev lo'
R 'ping -c 5 -i 0.1 127.0.0.1 | tail -2'

echo "=== PATH 2: iptables DROP, tcpdump still sees it ==="
R 'iptables -I INPUT -i lo -p icmp --icmp-type echo-request -j DROP -m comment --comment luban111'; echo "rule_exit=$?"
timeout 4 ip netns exec "$NS" tcpdump -U -l -i lo -nn -c 5 icmp > /tmp/luban111-verify-20261214/capture.log 2>&1 &
sleep 0.8
R 'ping -c 5 -i 0.15 127.0.0.1 | tail -3'
wait 2>/dev/null || true
echo "-- tcpdump --"
cat /tmp/luban111-verify-20261214/capture.log
echo "-- iptables counter --"
R 'iptables -nvL INPUT | grep luban111'
echo "-- bad config: unknown protocol --"
R 'iptables -I INPUT -p bogus -j DROP'; echo "bad_rule_exit=$?"
echo "-- rollback --"
R 'iptables -D INPUT -i lo -p icmp --icmp-type echo-request -j DROP -m comment --comment luban111'; echo "del_rule_exit=$?"
R 'ping -c 3 -i 0.1 127.0.0.1 | tail -2'

echo "=== PATH 3: listen backlog=1 overflow ==="
go build -o /tmp/luban111-verify-20261214/overflow /tmp/luban111-verify-20261214/overflow.go
R 'nstat -az TcpExtListenOverflows TcpExtListenDrops'
ip netns exec "$NS" /tmp/luban111-verify-20261214/overflow -mode server -port 9103 > /tmp/luban111-verify-20261214/server.log 2>&1 &
sleep 1
cat /tmp/luban111-verify-20261214/server.log
R 'ss -lnt | grep 9103'
ip netns exec "$NS" /tmp/luban111-verify-20261214/overflow -mode client -port 9103
R 'nstat -az TcpExtListenOverflows TcpExtListenDrops'
wait 2>/dev/null || true

echo "=== FINAL: host untouched ==="
echo "netns still present: $(ip netns list | tr '\n' ' ')"
ip -s link show lo | head -4
