#!/bin/sh
# 在 Ubuntu 24.04 上新建专属网络命名空间，复现"子网路由 + 有状态 SG + 无状态 NACL"。
# 只用 ip / nft / ping；不改动宿主默认网络，不删除任何已有资源。
set -eu
# 每次重跑请换一个 PREFIX：本脚本只创建资源，不删除任何已有命名空间或规则。
PREFIX=${PREFIX:-luban87b}
R=${PREFIX}-r    # 路由命名空间：模拟 VPC 路由器
C=${PREFIX}-c    # 客户端子网 10.87.1.0/24
S=${PREFIX}-s    # 服务子网   10.87.2.0/24
S2=${PREFIX}-s2  # 第二服务   10.87.3.0/24（用于安全组引用演示）

for ns in "$R" "$C" "$S" "$S2"; do
  ip netns add "$ns" 2>/dev/null || true
done
ip -n "$R" link add veth-c type veth peer name veth-c-r 2>/dev/null || true
ip -n "$R" link add veth-s type veth peer name veth-s-r 2>/dev/null || true
ip -n "$R" link add veth-s2 type veth peer name veth-s2-r 2>/dev/null || true
ip -n "$R" link set veth-c netns "$C" 2>/dev/null || true
ip -n "$R" link set veth-s netns "$S" 2>/dev/null || true
ip -n "$R" link set veth-s2 netns "$S2" 2>/dev/null || true

ip -n "$C" addr add 10.87.1.10/24 dev veth-c 2>/dev/null || true
ip -n "$C" link set veth-c up
ip -n "$C" route add default via 10.87.1.1 2>/dev/null || true

ip -n "$S" addr add 10.87.2.10/24 dev veth-s 2>/dev/null || true
ip -n "$S" link set veth-s up
ip -n "$S" route add default via 10.87.2.1 2>/dev/null || true

ip -n "$S2" addr add 10.87.3.10/24 dev veth-s2 2>/dev/null || true
ip -n "$S2" link set veth-s2 up
ip -n "$S2" route add default via 10.87.3.1 2>/dev/null || true

ip -n "$R" addr add 10.87.1.1/24 dev veth-c-r 2>/dev/null || true
ip -n "$R" addr add 10.87.2.1/24 dev veth-s-r 2>/dev/null || true
ip -n "$R" addr add 10.87.3.1/24 dev veth-s2-r 2>/dev/null || true
for v in veth-c-r veth-s-r veth-s2-r; do ip -n "$R" link set "$v" up; done
ip netns exec "$R" sysctl -w net.ipv4.ip_forward=1 >/dev/null

echo "===== 1. 基线：客户端能跨子网 ping 通服务 ====="
ip netns exec "$C" ping -c 2 -W 1 10.87.2.10 || true

echo
echo "===== 2. 失败路径一：无状态 NACL 只放行入站 ICMP，回包被丢 ====="
ip netns exec "$S" nft add table ip nacl87 2>/dev/null || true
ip netns exec "$S" nft add chain ip nacl87 input '{ type filter hook input priority 0; policy drop; }' 2>/dev/null || true
ip netns exec "$S" nft add chain ip nacl87 output '{ type filter hook output priority 0; policy drop; }' 2>/dev/null || true
ip netns exec "$S" nft add rule ip nacl87 input icmp type echo-request accept 2>/dev/null || true
ip netns exec "$S" nft add rule ip nacl87 input ct state established,related accept 2>/dev/null || true
echo "-- 服务端已装规则（注意：output 默认 drop，没有 echo-reply 放行）--"
ip netns exec "$S" nft list table ip nacl87
echo "-- 客户端 ping：请求到了、回包出不来 --"
ip netns exec "$C" ping -c 2 -W 1 10.87.2.10 || true

echo
echo "===== 3. 回滚：显式放行出站回包，立即恢复 ====="
ip netns exec "$S" nft add rule ip nacl87 output icmp type echo-reply accept 2>/dev/null || true
ip netns exec "$C" ping -c 2 -W 1 10.87.2.10 || true

echo
echo "===== 4. 有状态安全组：只写入站允许，回包自动放行 ====="
ip netns exec "$S2" nft add table ip sg87 2>/dev/null || true
ip netns exec "$S2" nft add chain ip sg87 input '{ type filter hook input priority 0; policy drop; }' 2>/dev/null || true
ip netns exec "$S2" nft add chain ip sg87 output '{ type filter hook output priority 0; policy drop; }' 2>/dev/null || true
ip netns exec "$S2" nft add rule ip sg87 input ct state established,related accept 2>/dev/null || true
ip netns exec "$S2" nft add rule ip sg87 output ct state established,related accept 2>/dev/null || true
ip netns exec "$S2" nft add rule ip sg87 input icmp type echo-request ct state new accept 2>/dev/null || true
echo "-- 服务 2 的规则（入站只写 echo-request，出站靠 established）--"
ip netns exec "$S2" nft list table ip sg87
echo "-- 客户端 ping 服务 2：通 --"
ip netns exec "$C" ping -c 2 -W 1 10.87.3.10 || true

echo
echo "===== 5. 失败路径二：拿错默认网关，跨子网不通 ====="
ip -n "$C" route change default via 10.87.1.9 2>/dev/null || true
ip netns exec "$C" ping -c 2 -W 1 10.87.3.10 || true
echo "-- 恢复正确网关 --"
ip -n "$C" route change default via 10.87.1.1 2>/dev/null || true
ip netns exec "$C" ping -c 2 -W 1 10.87.3.10 || true

echo
echo "===== 6. 跨命名空间地址表（核对网段规划）====="
echo "-- $C --"; ip -n "$C" -br addr show veth-c
echo "-- $S --"; ip -n "$S" -br addr show veth-s
echo "-- $S2 --"; ip -n "$S2" -br addr show veth-s2
