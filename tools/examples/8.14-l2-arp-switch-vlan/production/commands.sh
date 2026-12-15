#!/bin/sh
# 8.14 生产版：只读观测，不改接口、不写转发表、不删邻居缓存。
# 在已能 ssh 登录的 Ubuntu 上执行；ssh 命令本身不含凭据，使用用户已配置的公钥。
echo '=== ENV ==='
hostname
uname -a
ip -V
bridge -V
tcpdump --version 2>&1 | head -2

echo '=== NORMAL 1: ARP 广播请求（ping 同网段未用地址触发）==='
timeout 6 tcpdump -i docker0 -nn -e -c 2 arp 2>/dev/null & TP=$!
ping -c 1 -W 1 172.17.0.254 >/dev/null 2>&1 || true
wait $TP
ip neigh show 172.17.0.254

echo '=== NORMAL 2: 真实邻居缓存与交换转发表 ==='
ip neigh show dev docker0 | head -6
bridge fdb show br docker0 | grep -v permanent | head -8
ip -d link show dev docker0 | grep -oE 'ageing_time [0-9]+|stp_state [0-9]+|priority [0-9]+|bridge_id [^ ]+|designated_root [^ ]+|root_path_cost [0-9]+|vlan_filtering [0-9]+|vlan_protocol [^ ]+|vlan_default_pvid [0-9]+'

echo '=== NORMAL 3: 真实 VLAN 表（默认 VLAN 1）==='
bridge vlan show br docker0 | head -8

echo '=== FAIL 1: 同网段无回应的 ARP（目标不存在）==='
ping -c 2 -W 1 172.17.0.254 2>&1 | tail -6
ip neigh show 172.17.0.254

echo '=== FAIL 2: 跨广播域误当同网段（另一个 bridge）==='
ip route get 172.18.0.2 2>&1 | head -2
ping -c 2 -W 1 172.18.0.2 2>&1 | tail -6
ip neigh show 172.18.0.2

echo '=== ROLLBACK/DRY-RUN CHECK: 只读验证后状态未变 ==='
ip -d link show dev docker0 | grep -oE 'state [A-Z]+|ageing_time [0-9]+|stp_state [0-9]+|vlan_filtering [0-9]+'
