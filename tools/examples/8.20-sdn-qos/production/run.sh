#!/usr/bin/env bash
# 8.20 生产版：在 Linux 上用真实 tc/iproute2 建 HTB 树，按目的 IP 分流，验证限速与入向丢包。
# 只操作本脚本自建的 veth / netns / qdisc，退出时全部回收；不碰任何既有网桥或规则。
set -u
DEV=v820a
PEER=v820b
NS=ns820
LOCAL=192.0.2.1   # TEST-NET-1，仅用于本实验，不会路由到公网
REMOTE=192.0.2.2

cleanup() {
  tc qdisc del dev "$DEV" root 2>/dev/null || true
  ip netns del "$NS" 2>/dev/null || true
  ip link del "$DEV" 2>/dev/null || true
}
trap cleanup EXIT
cleanup # 先清掉可能残留的旧实验资源（仅同名）

echo "### 0 环境和版本"
tc -V
echo "kernel $(uname -r)"

echo "### 1 建两台对端（veth + netns），C 端在命名空间里"
ip link add "$DEV" type veth peer name "$PEER"
ip netns add "$NS"
ip link set "$PEER" netns "$NS"
ip addr add "$LOCAL/24" dev "$DEV"
ip link set "$DEV" up
ip netns exec "$NS" ip addr add "$REMOTE/24" dev "$PEER"
ip netns exec "$NS" ip link set "$PEER" up
ip netns exec "$NS" ip link set lo up
ip route add "$REMOTE/32" dev "$DEV" 2>/dev/null || true
ping -c 2 -q "$REMOTE" 2>&1 | tail -2

echo "### 2 建 HTB 树：根 100kbit，三分支 rate 30/10/60，ceil 都 100"
tc qdisc add dev "$DEV" root handle 1: htb default 12 r2q 1000
tc class add dev "$DEV" parent 1: classid 1:1  htb rate 100kbit ceil 100kbit
tc class add dev "$DEV" parent 1:1 classid 1:10 htb rate 30kbit  ceil 100kbit
tc class add dev "$DEV" parent 1:1 classid 1:11 htb rate 10kbit  ceil 100kbit
tc class add dev "$DEV" parent 1:1 classid 1:12 htb rate 60kbit  ceil 100kbit
tc filter add dev "$DEV" protocol ip parent 1:0 prio 1 u32 \
  match ip dst "$REMOTE/32" flowid 1:10
echo "-- 生成的树（rate/ceil 真实回显）--"
tc class show dev "$DEV" | sed -E 's/burst [0-9]+b cburst [0-9]+b //'

echo "### 3 验证分流：目的 IP 命中 filter → 进 1:10（30kbit），不是默认 1:12"
ping -c 20 -q "$REMOTE" 2>&1 | tail -2
echo "-- 发 20 包后各分支 Sent 计数 --"
tc -s class show dev "$DEV" | awk '/class htb 1:(10|11|12|1) /{cls=$3; getline; print cls, $1, $2, $4}'

echo "### 3b 失败路径一：单位写错——kbps 是千字节/秒，100kbps 实际变成 800Kbit（8 倍）"
tc class add dev "$DEV" parent 1:1 classid 1:13 htb rate 100kbps ceil 100kbps 2>/dev/null || true
tc class show dev "$DEV" | awk '/class htb 1:13 /'
echo "-- 对照：kbit 写法 100kbit 就是 100Kbit --"
tc class show dev "$DEV" | awk '/class htb 1:1 root/'

echo "### 4 失败路径二：入向只能丢——给命名空间端加入向 police，超速率直接丢"
ip netns exec "$NS" tc qdisc add dev "$PEER" ingress
ip netns exec "$NS" tc filter add dev "$PEER" parent ffff: protocol ip prio 1 u32 \
  match ip src "$LOCAL/32" police rate 8kbit burst 200b drop flowid :1
echo "-- 入向 police 规则（drop 动作）--"
ip netns exec "$NS" tc -s filter show dev "$PEER" ingress | grep -E "police|Sent" | head -2
echo "-- 从本机以 0.01s 间隔发 40 包（≈24kbit，超过 8kbit），命名空间侧统计丢包 --"
ping -c 40 -i 0.01 -q "$REMOTE" 2>&1 | tail -2
ip netns exec "$NS" tc -s filter show dev "$PEER" ingress | grep -E "police|Sent" | head -2

echo "### 5 可退：拆掉全部自建 qdisc / netns / veth"
ip netns exec "$NS" tc qdisc del dev "$PEER" ingress 2>/dev/null || true
echo "rollback done (trap 会在退出时清理 veth/netns/HTB)"
