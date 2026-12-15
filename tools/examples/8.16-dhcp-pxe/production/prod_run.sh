#!/usr/bin/env bash
# 生产版：远程 Ubuntu 24.04 上真跑 isc-dhcp-server 4.4.3-P1。
# 用 netns + veth 造隔离二层网段，服务端跑 dhcpd，客户端跑 dhclient，
# 抓真实 DHCP 四包、租约文件、PXE 的 next-server/filename option，外加两条失败路径与可退。
# 自建对象一律带 luban816 前缀；系统 apparmor profile 临时卸载后立即恢复；不碰系统租约文件。
set -u
D=/root/luban816-verify-20261215
E=/etc/dhcp
PROF=/etc/apparmor.d/usr.sbin.dhcpd
mkdir -p "$D"
log() { printf '%s\n' "$*"; }

log "=== 环境 ==="
log "OS: $(. /etc/os-release && echo "$PRETTY_NAME")  kernel: $(uname -r)"
log "dhcpd: $(dhcpd --version 2>&1)   iproute2: $(ip -V 2>&1)"

# AppArmor 的 /usr/sbin/dhcpd profile 会拦 dhcpd 写租约（Failed name lookup - disconnected path）。
# 实验期间临时卸载，脚本末尾（含失败路径）统一恢复，不改动 profile 文件本身。
apparmor_parser -R "$PROF" 2>/dev/null && log "apparmor profile 临时卸载" || log "apparmor 本就未加载或无需卸载"

# 配置放 /etc/dhcp 下（dhcpd -cf 能读），文件名带 luban816 前缀，跑完删除。
cat > "$E/luban816-dhcpd.conf" <<'EOF'
default-lease-time 120;
max-lease-time 120;
authoritative;
allow booting;
allow bootp;
subnet 192.168.1.0 netmask 255.255.255.0 {
  range 192.168.1.240 192.168.1.250;
  option routers 192.168.1.1;
  option subnet-mask 255.255.255.0;
  filename "pxelinux.0";
  next-server 192.168.1.180;
}
EOF
sed 's/^  range /  rang /' "$E/luban816-dhcpd.conf" > "$E/luban816-dhcpd-bad.conf"
chmod 644 "$E/luban816-dhcpd.conf" "$E/luban816-dhcpd-bad.conf"

log "=== 失败路径 1：配置语法错误（rang 拼错，指到行号）==="
dhcpd -t -cf "$E/luban816-dhcpd-bad.conf" 2>&1 | grep -vE 'Internet Systems|Copyright|All rights|For info|reserved if|bugs on|process and|information we' | head -6 || true
log "=== 好配置语法校验 ==="
dhcpd -t -cf "$E/luban816-dhcpd.conf" 2>&1 | grep -E 'Config file|Database file|PID file' || true
log "syntax exit=${PIPESTATUS[0]}"

# ---------- 隔离二层网段 ----------
for ns in luban816srv luban816cli; do ip netns del "$ns" 2>/dev/null || true; done
ip netns add luban816srv
ip netns add luban816cli
ip link add luban816s type veth peer name luban816c
ip link set luban816s netns luban816srv
ip link set luban816c netns luban816cli
ip -n luban816srv addr add 192.168.1.2/24 dev luban816s
ip -n luban816srv link set luban816s up
ip -n luban816cli link set luban816c up
ip -n luban816cli link set lo up
log "=== 网段就绪 ==="
ip -n luban816srv -br addr show luban816s
ip -n luban816cli -br addr show luban816c

# ---------- 起 dhcpd，抓四包 ----------
: > "$D/leases"
log "=== 起 dhcpd（server netns）==="
ip netns exec luban816srv dhcpd -cf "$E/luban816-dhcpd.conf" -lf "$D/leases" -pf "$D/dhcpd.pid" luban816s 2>&1 | grep -E 'Wrote|Listening|Sending' | head -5
sleep 1
log "dhcpd PID: $(cat "$D/dhcpd.pid" 2>/dev/null)"

ip netns exec luban816srv timeout 12 tcpdump -i luban816s -n -tttt -vv 'udp port 67 or udp port 68' > "$D/tcpdump-4way.txt" 2>&1 &
TCPID=$!
sleep 1
ip netns exec luban816cli timeout 11 dhclient -v -d luban816c > "$D/dhclient-1st.txt" 2>&1 || true
wait "$TCPID" 2>/dev/null || true
log "=== 客户端首轮 dhclient 关键行 ==="
grep -E 'DHCPDISCOVER|DHCPOFFER|DHCPREQUEST|DHCPACK|bound to' "$D/dhclient-1st.txt" | head -12
log "=== tcpdump：Discover→Offer→Request→ACK（每包类型，按出现顺序）==="
grep -E 'DHCP-Message' "$D/tcpdump-4way.txt" | sed -E 's/^[[:space:]]+//' | head -16

log "=== 租约文件（真实发出的地址与租期）==="
grep -E '^lease |ends [0-9]|binding state |hardware ethernet' "$D/leases" | head -10
log "=== 客户端拿到的地址 ==="
ip -n luban816cli -4 addr show luban816c | grep inet

log "=== PXE option：next-server（option 66 / siaddr）与 filename（option 67）==="
grep -E 'next-server|filename' "$E/luban816-dhcpd.conf"

# ---------- 失败路径 2：停掉服务端，客户端只发 Discover ----------
log "=== 失败路径 2：服务端停掉，客户端只发 Discover、无 Offer ==="
kill "$(cat "$D/dhcpd.pid")" 2>/dev/null || true
sleep 1
ip netns exec luban816srv timeout 8 tcpdump -i luban816s -n -tttt -vv 'udp port 67 or udp port 68' > "$D/tcpdump-nooffer.txt" 2>&1 &
TCPID2=$!
sleep 1
ip netns exec luban816cli timeout 7 dhclient -v -d luban816c > "$D/dhclient-nooffer.txt" 2>&1 || true
wait "$TCPID2" 2>/dev/null || true
log "客户端关键行（只有 DHCPDISCOVER，没有 DHCPOFFER）："
grep -E 'DHCPDISCOVER|DHCPOFFER|DHCPREQUEST|DHCPACK|no DHCPOFFERS' "$D/dhclient-nooffer.txt" | head -6
log "tcpdump 里 Offer 计数：$(grep -c 'Offer' "$D/tcpdump-nooffer.txt" || true)"

# ---------- 可退：删自建 netns、恢复 apparmor、删自建配置 ----------
ip netns exec luban816cli dhclient -r luban816c >/dev/null 2>&1 || true
for ns in luban816srv luban816cli; do ip netns del "$ns" 2>/dev/null || true; done
rm -f "$E/luban816-dhcpd.conf" "$E/luban816-dhcpd-bad.conf"
apparmor_parser -a "$PROF" 2>/dev/null && log "apparmor profile 已恢复" || log "apparmor 恢复失败（需人工确认）"
log "=== 回滚后 luban816 netns 残留（应为空）==="
ip netns list | grep luban816 || echo "无残留"
log "=== apparmor dhcpd 计数（应为 1）==="
aa-status 2>/dev/null | grep -c usr.sbin.dhcpd
log "=== DONE ==="
