#!/usr/bin/env bash
# 8.18 生产版：在一台真实 Linux 上，用隔离 network namespace 复现
#   ① LACP bond 双网卡冗余（查 /proc/net/bonding、断一根看 MII）
#   ② 三层 ECMP 双 nexthop（同目的、不同源走不同路径；断一条自动回退）
# 只创建本脚本自己的 netns/链路，结尾清理；不碰宿主机既有网络。
set -euo pipefail

NS=lns818fabric
P="ip netns exec $NS"

cleanup() { ip netns del "$NS" 2>/dev/null || true; }
trap cleanup EXIT
cleanup                       # 若上次残留，先清自己的名字
ip netns add "$NS"
$P ip link set lo up

echo "=== 本机环境 ==="
uname -s -r
grep '^PRETTY_NAME' /etc/os-release

echo
echo "=== ① LACP bond：2 slave，802.3ad ==="
$P ip link add bond818 type bond mode 802.3ad miimon 100 xmit_hash_policy layer3+4
$P ip link add s818a type veth peer name p818a
$P ip link add s818b type veth peer name p818b
$P ip link set s818a master bond818
$P ip link set s818b master bond818
for i in s818a s818b p818a p818b; do $P ip link set "$i" up; done
$P ip link set bond818 up
$P sh -c 'cat /proc/net/bonding/bond818' \
  | grep -E 'Bonding Mode|Transmit Hash|MII Status: up|Slave Interface|LACP active'

echo
echo "--- 断开 slave s818b：MII 应转 down，Link Failure Count 自增 ---"
$P ip link set s818b down
sleep 1
$P sh -c 'cat /proc/net/bonding/bond818' | grep -A4 'Slave Interface: s818b'
echo "--- 恢复 s818b：---"
$P ip link set s818b up
sleep 1
$P sh -c 'cat /proc/net/bonding/bond818' | grep -A2 'Slave Interface: s818b'

echo
echo "=== ② 三层 ECMP：默认路由两条 nexthop ==="
$P ip link add e818a type veth peer name e818ap
$P ip link add e818b type veth peer name e818bp
$P ip addr add 10.81.0.2/24 dev e818a
$P ip addr add 10.81.1.2/24 dev e818b
for i in e818a e818b e818ap e818bp; do $P ip link set "$i" up; done
$P ip route add default \
  nexthop via 10.81.0.1 dev e818a weight 1 \
  nexthop via 10.81.1.1 dev e818b weight 1
$P ip route

echo
echo "--- 同目的 8.8.8.8，换源地址：ECMP 走不同 nexthop ---"
$P ip route get 8.8.8.8 from 10.81.0.2
$P ip route get 8.8.8.8 from 10.81.1.2

echo
echo "--- 断掉 e818b 这条 nexthop：流量回退到另一条 ---"
$P ip link set e818b down
$P ip route get 8.8.8.8 from 10.81.1.2

echo
echo "=== 回退：清理本次自建 netns ==="
cleanup
ip netns list | grep -q "$NS" && echo "残留！" || echo "已清理，$NS 不存在"
