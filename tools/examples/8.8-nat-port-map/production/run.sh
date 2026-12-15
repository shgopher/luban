#!/usr/bin/env bash
# 远程 Ubuntu 24.04.1：用 netns + iptables 真做 SNAT / DNAT / PAT。
# 只创建 luban88* 命名空间与其中的规则；退出只停自己起的进程，不删任何既有对象。
set -u
RUN=${RUN:-/root/luban88-verify-20261214/production}
IN=luban88in
RT=luban88rt
OUT=luban88out
EXTHOST=198.51.100.2
RTINT=198.51.100.1
INHOST=10.88.0.2
INRT=10.88.0.1
SNAT_RULE='-o v88r1 -s 10.88.0.0/24 -p tcp --dport 19093 -j MASQUERADE'
DNAT_RULE='-i v88r1 -p tcp --dport 19088 -j DNAT --to-destination 10.88.0.2:19080'
PIDS=""

cleanup() {
  for p in $PIDS; do kill "$p" 2>/dev/null || true; done
}
trap cleanup EXIT

echo "=== 0 环境 ==="
"$(command -v bash)" -c 'cat /etc/os-release | head -1; uname -r; go version'

echo "=== 1 建网（三个自建 netns + 两对 veth） ==="
for ns in "$IN" "$RT" "$OUT"; do
  ip netns list | grep -qw "$ns" || ip netns add "$ns"
done
ip link show v88i0 >/dev/null 2>&1 || {
  ip link add v88i0 type veth peer name v88r0
  ip link set v88i0 netns "$IN"
  ip link set v88r0 netns "$RT"
}
ip link show v88o0 >/dev/null 2>&1 || {
  ip link add v88o0 type veth peer name v88r1
  ip link set v88o0 netns "$OUT"
  ip link set v88r1 netns "$RT"
}
ip netns exec "$IN" ip addr add "$INHOST/24" dev v88i0 2>/dev/null || true
ip netns exec "$IN" ip addr add 10.88.0.3/32 dev v88i0 2>/dev/null || true
ip netns exec "$RT" ip addr add "$INRT/24" dev v88r0 2>/dev/null || true
ip netns exec "$RT" ip addr add "$RTINT/24" dev v88r1 2>/dev/null || true
ip netns exec "$OUT" ip addr add "$EXTHOST/24" dev v88o0 2>/dev/null || true
for pair in "$IN v88i0" "$IN lo" "$RT v88r0" "$RT v88r1" "$RT lo" "$OUT v88o0" "$OUT lo"; do
  set -- $pair
  ip netns exec "$1" ip link set "$2" up
done
ip netns exec "$IN" ip route replace default via "$INRT"
# 外侧故意不放默认路由：没有 SNAT 时服务端找不到回 10.88.0.0/24 的路。
ip netns exec "$OUT" ip route del 10.88.0.0/24 via "$RTINT" 2>/dev/null || true
ip netns exec "$RT" sysctl -w net.ipv4.ip_forward=1 >/dev/null
echo "内网默认路由：$(ip netns exec "$IN" ip route | grep default)"
echo "外侧路由：$(ip netns exec "$OUT" ip route | tr '\n' ';')"

echo "=== 2 起两个真实 HTTP 后端 ==="
: >"$RUN/in-server.log"; : >"$RUN/out-server.log"
go build -o "$RUN/who" "$RUN/who.go"
go build -o "$RUN/pat" "$RUN/pat.go"
ip netns exec "$IN" "$RUN/who" -listen "$INHOST:19080" -tag internal >"$RUN/in-server.log" 2>&1 & PIDS="$PIDS $!"
ip netns exec "$OUT" "$RUN/who" -listen "$EXTHOST:19093" -tag external >"$RUN/out-server.log" 2>&1 & PIDS="$PIDS $!"
for i in 1 2 3 4 5 6 7 8 9 10; do
  if ip netns exec "$OUT" curl --noproxy '*' -sS --max-time 2 -o /dev/null "http://$EXTHOST:19093/health"; then break; fi
  sleep 0.2
done
echo "后端健康：$(ip netns exec "$OUT" curl --noproxy '*' -sS --max-time 2 -o /dev/null -w '%{http_code}' "http://$EXTHOST:19093/health")"

echo "=== 3 场景 A：有 MASQUERADE，出向源 IP 被改写 ==="
ip netns exec "$RT" sh -c "iptables -t nat -C POSTROUTING $SNAT_RULE 2>/dev/null || iptables -t nat -A POSTROUTING $SNAT_RULE"
echo "规则：$(ip netns exec "$RT" iptables -t nat -S POSTROUTING | grep 19093)"
ip netns exec "$IN" curl --noproxy '*' -sS --max-time 4 "http://$EXTHOST:19093/who"
echo "外侧服务端记录：$(tail -1 "$RUN/out-server.log")"

echo "=== 4 场景 B：撤掉 MASQUERADE，回包无路可走 ==="
B_BEFORE=$(wc -l <"$RUN/out-server.log")
ip netns exec "$RT" iptables -t nat -D POSTROUTING -o v88r1 -s 10.88.0.0/24 -p tcp --dport 19093 -j MASQUERADE
ip netns exec "$IN" curl --noproxy '*' -sS --max-time 2 "http://$EXTHOST:19093/who" 2>&1 || echo "curl 退出码=$?"
echo "外侧服务端日志：撤规则前 $B_BEFORE 行，撤规则后 $(wc -l <"$RUN/out-server.log") 行（握手未完成，无新请求）"
echo "规则数（撤后）：$(ip netns exec "$RT" iptables -t nat -S POSTROUTING | grep -c 19093)"
ip netns exec "$RT" sh -c "iptables -t nat -C POSTROUTING $SNAT_RULE 2>/dev/null || iptables -t nat -A POSTROUTING $SNAT_RULE"
echo "回滚后规则数：$(ip netns exec "$RT" iptables -t nat -S POSTROUTING | grep -c 19093)"
echo "回滚后再试：$(ip netns exec "$IN" curl --noproxy '*' -sS --max-time 3 "http://$EXTHOST:19093/who")"

echo "=== 5 场景 C：DNAT 把公网端口转进内网 ==="
ip netns exec "$RT" sh -c "iptables -t nat -C PREROUTING $DNAT_RULE 2>/dev/null || iptables -t nat -A PREROUTING $DNAT_RULE"
echo "规则：$(ip netns exec "$RT" iptables -t nat -S PREROUTING | grep 19088)"
echo "外侧客户端收到：$(ip netns exec "$OUT" curl --noproxy '*' -sS --max-time 4 "http://$RTINT:19088/who")"
echo "内侧服务端记录：$(tail -1 "$RUN/in-server.log")"

echo "=== 6 场景 D：撤掉 DNAT，端口上没有监听者 ==="
ip netns exec "$RT" iptables -t nat -D PREROUTING -i v88r1 -p tcp --dport 19088 -j DNAT --to-destination "$INHOST:19080"
ip netns exec "$OUT" curl --noproxy '*' -sS --max-time 2 "http://$RTINT:19088/who" 2>&1 || echo "curl 退出码=$?"
ip netns exec "$RT" sh -c "iptables -t nat -C PREROUTING $DNAT_RULE 2>/dev/null || iptables -t nat -A PREROUTING $DNAT_RULE"
echo "回滚后再试：$(ip netns exec "$OUT" curl --noproxy '*' -sS --max-time 3 "http://$RTINT:19088/who")"

echo "=== 7 场景 E：两个内网 IP 同本地端口 19090，PAT 分配不同外部端口 ==="
ip netns exec "$IN" "$RUN/pat" -server "$EXTHOST:19093"
echo "外侧服务端看到：$(grep 'reqtag=pat' "$RUN/out-server.log" | tail -2 | tr '\n' ';')"

echo "=== 8 场景 F：NAT 规则计数器证明改写发生过 ==="
echo "/proc/net/nf_conntrack：$(ip netns exec "$RT" ls /proc/net/nf_conntrack 2>&1 | head -1)"
ip netns exec "$RT" iptables -t nat -L POSTROUTING -v -n | grep MASQUERADE
ip netns exec "$RT" iptables -t nat -L PREROUTING -v -n | grep DNAT

echo "=== 9 场景 G：NAT 不改应用层 XFF ==="
ip netns exec "$OUT" curl --noproxy '*' -sS -H 'X-Forwarded-For: 1.2.3.4' "http://$RTINT:19088/who"
echo "内侧服务端记录：$(tail -1 "$RUN/in-server.log")"
echo "=== 完成：只停自建进程，netns/规则保留供核查 ==="
