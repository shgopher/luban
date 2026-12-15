#!/usr/bin/env bash
# 生产版：Linux netns + iproute2 真隧道。仅创建/清理本脚本自有的 l819a/l819b 命名空间。
set -eu
IP=/usr/sbin/ip
NS_A=l819a
NS_B=l819b
cleanup() {
  for ns in "$NS_A" "$NS_B"; do
    if "$IP" netns list | grep -qw "$ns"; then "$IP" netns del "$ns"; fi
  done
}
trap cleanup EXIT
cleanup

p() { echo; echo "== $1 =="; }
ping2() { "$IP" netns exec "$1" ping -c 2 -W 1 "$2" 2>&1 | tail -2 || true; }

p ENV
uname -sr
"$IP" -V
p UNDERLAY
"$IP" netns add "$NS_A"; "$IP" netns add "$NS_B"
"$IP" link add v819a type veth peer name v819b
"$IP" link set v819a netns "$NS_A"; "$IP" link set v819b netns "$NS_B"
"$IP" -n "$NS_A" addr add 172.19.0.1/30 dev v819a; "$IP" -n "$NS_A" link set v819a up
"$IP" -n "$NS_B" addr add 172.19.0.2/30 dev v819b; "$IP" -n "$NS_B" link set v819b up
ping2 "$NS_A" 172.19.0.2

p GRE
"$IP" netns exec "$NS_A" "$IP" tunnel add gre819 mode gre remote 172.19.0.2 local 172.19.0.1 ttl 64
"$IP" netns exec "$NS_B" "$IP" tunnel add gre819 mode gre remote 172.19.0.1 local 172.19.0.2 ttl 64
"$IP" -n "$NS_A" addr add 10.19.1.1/30 dev gre819; "$IP" -n "$NS_A" link set gre819 up
"$IP" -n "$NS_B" addr add 10.19.1.2/30 dev gre819; "$IP" -n "$NS_B" link set gre819 up
ping2 "$NS_A" 10.19.1.2

p VXLAN
mkvx() { # ns id
  "$IP" netns exec "$1" "$IP" link add vx819 type vxlan id "$2" \
    local 172.19.0.1 remote 172.19.0.2 dstport 4789 dev v819a 2>/dev/null || \
  "$IP" netns exec "$1" "$IP" link add vx819 type vxlan id "$2" \
    local 172.19.0.2 remote 172.19.0.1 dstport 4789 dev v819b
}
mkvx "$NS_A" 101; mkvx "$NS_B" 101
"$IP" -n "$NS_A" addr add 10.19.2.1/30 dev vx819; "$IP" -n "$NS_A" link set vx819 up
"$IP" -n "$NS_B" addr add 10.19.2.2/30 dev vx819; "$IP" -n "$NS_B" link set vx819 up
ping2 "$NS_A" 10.19.2.2
"$IP" -n "$NS_A" -d link show vx819 | grep -E 'vxlan id|mtu' | head -2
"$IP" netns exec "$NS_A" bridge fdb show dev vx819 | head -1

p CAPTURE
ready() { for _ in 1 2 3 4 5 6 7 8 9 10; do grep -q 'listening on' "$1" 2>/dev/null && return 0; sleep 0.1; done; return 0; }
timeout 4 "$IP" netns exec "$NS_A" tcpdump -n -i v819a -c 4 > /tmp/l819-gre-cap.txt 2>&1 &
CAP=$!
ready /tmp/l819-gre-cap.txt
ping2 "$NS_A" 10.19.1.2 >/dev/null
wait "$CAP" || true
grep -E 'GREv0' /tmp/l819-gre-cap.txt | sed -E 's/^[0-9:.]+ //' | head -2
timeout 4 "$IP" netns exec "$NS_A" tcpdump -n -i v819a -c 4 > /tmp/l819-vx-cap.txt 2>&1 &
CAP=$!
ready /tmp/l819-vx-cap.txt
ping2 "$NS_A" 10.19.2.2 >/dev/null
wait "$CAP" || true
grep -E 'VXLAN, flags' /tmp/l819-vx-cap.txt | sed -E 's/^[0-9:.]+ //' | head -2

p FAIL_VNI_MISMATCH
"$IP" -n "$NS_B" link del vx819
"$IP" netns exec "$NS_B" "$IP" link add vx819 type vxlan id 102 local 172.19.0.2 remote 172.19.0.1 dstport 4789 dev v819b
"$IP" -n "$NS_B" addr add 10.19.2.2/30 dev vx819; "$IP" -n "$NS_B" link set vx819 up
ping2 "$NS_A" 10.19.2.2
p ROLLBACK_VNI
"$IP" -n "$NS_B" link del vx819
"$IP" netns exec "$NS_B" "$IP" link add vx819 type vxlan id 101 local 172.19.0.2 remote 172.19.0.1 dstport 4789 dev v819b
"$IP" -n "$NS_B" addr add 10.19.2.2/30 dev vx819; "$IP" -n "$NS_B" link set vx819 up
"$IP" -n "$NS_A" neigh flush dev vx819
"$IP" -n "$NS_B" neigh flush dev vx819
ping2 "$NS_A" 10.19.2.2

p FAIL_FDB_MISSING
"$IP" netns exec "$NS_A" bridge fdb del 00:00:00:00:00:00 dev vx819 dst 172.19.0.2 via v819a self permanent
"$IP" -n "$NS_A" neigh flush dev vx819
ping2 "$NS_A" 10.19.2.2
p ROLLBACK_FDB
"$IP" netns exec "$NS_A" bridge fdb add 00:00:00:00:00:00 dev vx819 dst 172.19.0.2 via v819a self permanent
"$IP" -n "$NS_A" neigh flush dev vx819
ping2 "$NS_A" 10.19.2.2
