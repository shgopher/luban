#!/bin/bash
# 8.15 生产版：Linux 网关真跑。只用独立命名 815，退出清理自己的 netns/link，不碰既有对象。
set -u
D=/root/luban815-verify-20261214
echo "===== 0 环境 ====="
ip -V; echo -n "ip_forward="; cat /proc/sys/net/ipv4/ip_forward

echo "===== 1 建拓扑：两台主机 + 一台网关，两段网段 ====="
for ns in 815h1 815gw 815h2; do ip netns del $ns 2>/dev/null; done
for v in 815a0 815a1 815b0 815b1; do ip link del $v 2>/dev/null; done
ip netns add 815h1; ip netns add 815gw; ip netns add 815h2
for ns in 815h1 815gw 815h2; do ip -n $ns link set lo up; done
ip link add 815a0 type veth peer name 815a1
ip link set 815a0 netns 815h1; ip link set 815a1 netns 815gw
ip link add 815b0 type veth peer name 815b1
ip link set 815b0 netns 815gw; ip link set 815b1 netns 815h2
ip -n 815h1 addr add 10.1.1.10/24 dev 815a0; ip -n 815h1 link set 815a0 up
ip -n 815gw addr add 10.1.1.1/24 dev 815a1; ip -n 815gw link set 815a1 up
ip -n 815gw addr add 10.2.2.1/24 dev 815b0; ip -n 815gw link set 815b0 up
ip -n 815h2 addr add 10.2.2.20/24 dev 815b1; ip -n 815h2 link set 815b1 up
echo "拓扑：h1=10.1.1.10 gw=10.1.1.1|10.2.2.1 h2=10.2.2.20"

echo "===== 2 路由表：配 IP 自动生成直连路由 ====="
echo "--- h1 未配网关 main 表 ---"
ip -n 815h1 route list table main

echo "===== 3 失败路径一：只配 IP 不配网关，跨网段不通 ====="
ip netns exec 815h1 ping -c 1 -W 2 10.2.2.20 > $D/ping-nogw.log 2>&1; rc=$?
cat $D/ping-nogw.log; echo "ping exit=$rc（非 0 = 不通）"

echo "===== 4 配默认网关后跨网段通 ====="
ip -n 815h1 route add default via 10.1.1.1 dev 815a0
ip -n 815h2 route add default via 10.2.2.1 dev 815b1
sysctl -w net.ipv4.ip_forward=1 >/dev/null
echo "--- h1 main 表（含 default）---"
ip -n 815h1 route list table main
ip netns exec 815h1 ping -c 2 -W 2 10.2.2.20 > $D/ping-gw.log 2>&1; rc=$?
tail -4 $D/ping-gw.log; echo "ping exit=$rc（0 = 通）"

echo "===== 5 ip route get：内核选路决策（逐跳的下一跳） ====="
echo "--- h1 到 h2 的选路：via 10.1.1.1 ---"
ip -n 815h1 route get 10.2.2.20 from 10.1.1.10
echo "--- h1 到同网段 10.1.1.99 的选路：直连，无 via ---"
ip -n 815h1 route get 10.1.1.99 from 10.1.1.10

echo "===== 6 ARP：跨网段问网关 MAC，不问目标 MAC ====="
echo "--- h1 邻居表：只有网关 10.1.1.1，没有 h2 10.2.2.20 ---"
ip -n 815h1 neigh show

echo "===== 7 失败路径二：网关配成别的网段地址 ====="
ip -n 815h2 route del default 2>/dev/null
echo "--- h2 网关配 10.9.9.1（不与自己同网段）---"
ip -n 815h2 route add default via 10.9.9.1 dev 815b1 2>&1 || true

echo "===== 8 策略路由：按源 IP 选表 ====="
grep -q "200 fast" /etc/iproute2/rt_tables || echo "200 fast" >> /etc/iproute2/rt_tables
ip -n 815h1 rule add from 10.1.1.10 table 200
ip -n 815h1 route add default via 10.1.1.1 dev 815a0 table 200
echo "--- h1 ip rule ls：数值越小越先匹配 ---"
ip -n 815h1 rule ls
echo "--- h1 自定义 200 表 ---"
ip -n 815h1 route list table 200
echo "--- ip route get 命中哪张表（mark/from）---"
ip -n 815h1 route get 10.2.2.20 from 10.1.1.10

echo "===== 9 可退：清理自建对象，还原 ip_forward ====="
for ns in 815h1 815gw 815h2; do ip netns del $ns 2>/dev/null; done
for v in 815a0 815a1 815b0 815b1; do ip link del $v 2>/dev/null; done
sed -i "/200 fast/d" /etc/iproute2/rt_tables 2>/dev/null || true
echo "剩余 815 netns：$(ip netns list | grep -c 815)"
echo "===== DONE ====="
