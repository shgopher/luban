#!/usr/bin/env bash
# 8.2 生产版：远程 Ubuntu 上用 netns + veth + netem 造 40ms RTT（单程 20ms），
# 暖场耗尽 QuickAck 后，真实复现 Nagle + 延迟确认把两次小写卡成 40ms+ 的连招，
# 再验证关 Nagle 后 GAP 归零。另测拥塞控制切换（cubic<->reno）与失败路径。
# 只创建本脚本命名空间下的临时对象；拥塞控制改回原值；不触碰既有网络/进程/数据。
set -u
RUN_TAG="luban82-$(date +%s)"
NS_C="n82c-${RUN_TAG}"; NS_S="n82s-${RUN_TAG}"
V_C="v82c$(date +%s | tail -c 3)"; V_S="v82s$(date +%s | tail -c 3)"
IP_S="10.99.82.2"; WORK="/root/${RUN_TAG}"; BIN="${WORK}/nagle"
mkdir -p "${WORK}"
CONG_ORIG=$(cat /proc/sys/net/ipv4/tcp_congestion_control)
cleanup() {
  kill "${SRV_PID:-}" 2>/dev/null || true
  kill "${TCP_PID:-}" 2>/dev/null || true
  echo "${CONG_ORIG}" > /proc/sys/net/ipv4/tcp_congestion_control 2>/dev/null || true
  ip netns del "${NS_C}" 2>/dev/null || true
  ip netns del "${NS_S}" 2>/dev/null || true
  # 保留 ${WORK} 供检查，不删除任何文件
}
trap cleanup EXIT

echo "=== ENV ==="
. /etc/os-release && echo "OS=${PRETTY_NAME} KERNEL=$(uname -r) GO=$(go version | awk '{print $3}')"
echo "CONG_ORIG=${CONG_ORIG} AVAIL=$(cat /proc/sys/net/ipv4/tcp_available_congestion_control)"

echo "=== BUILD ==="
cd "${WORK}"
printf 'module nagle82\n\ngo 1.22\n' > go.mod
cp /tmp/nagle.go "${WORK}/nagle.go"
go build -o "${BIN}" nagle.go && echo "BUILD_OK sha1=$(shasum "${BIN}" | awk '{print $1}')"

echo "=== NET TOPOLOGY ==="
ip netns add "${NS_C}"; ip netns add "${NS_S}"
ip link add "${V_C}" type veth peer name "${V_S}"
ip link set "${V_C}" netns "${NS_C}"; ip link set "${V_S}" netns "${NS_S}"
ip netns exec "${NS_C}" ip addr add 10.99.82.1/24 dev "${V_C}"
ip netns exec "${NS_S}" ip addr add "${IP_S}/24" dev "${V_S}"
ip netns exec "${NS_C}" ip link set "${V_C}" up; ip netns exec "${NS_S}" ip link set "${V_S}" up
ip netns exec "${NS_C}" ip link set lo up; ip netns exec "${NS_S}" ip link set lo up
ip netns exec "${NS_S}" tc qdisc add dev "${V_S}" root netem delay 20ms
echo "RTT_PING=$(ip netns exec "${NS_C}" ping -c 1 -W 2 "${IP_S}" 2>/dev/null | grep 'time=' | head -1 | sed 's/.*time=//')"

echo "=== SERVER (只收不回 -> 无数据可捎带 ACK) ==="
ip netns exec "${NS_S}" "${BIN}" server "${IP_S}:18082" > "${WORK}/srv.log" 2>&1 &
SRV_PID=$!; sleep 1; cat "${WORK}/srv.log"

echo "=== CASE A: 暖场后两次写 + Nagle (故障) ==="
ip netns exec "${NS_C}" timeout 8 tcpdump -i "${V_C}" -nn -ttt "tcp port 18082" > "${WORK}/cap.txt" 2>&1 &
TCP_PID=$!; sleep 1
ip netns exec "${NS_C}" "${BIN}" client "${IP_S}:18082" warm
sleep 1; echo "--- 服务端观测（A） ---"; grep SERVER_GAP "${WORK}/srv.log" | tail -1

echo "=== CASE B: 暖场后两次写 + 关 Nagle (修法) ==="
ip netns exec "${NS_C}" "${BIN}" client "${IP_S}:18082" warm-nodelay
sleep 1; echo "--- 服务端观测（A+B） ---"; grep SERVER_GAP "${WORK}/srv.log"
kill "${TCP_PID}" 2>/dev/null || true

echo "=== TCPDUMP 证据（暖场后 a/b 两段与 ACK） ==="
grep -E "seq 21:22|ack 22|seq 22:23|ack 23" "${WORK}/cap.txt" | head -4 | sed 's/^/  /'

echo "=== REPEAT x3: Nagle GAP 有值, 关 Nagle 归零（绝对值随延迟确认定时器相位漂移） ==="
for R in 1 2 3; do
  : > "${WORK}/srv.log"
  ip netns exec "${NS_C}" "${BIN}" client "${IP_S}:18082" warm >/dev/null 2>&1; sleep 1
  A=$(grep -ao 'SERVER_GAP_A_B=[0-9]*' "${WORK}/srv.log" | tail -1)
  : > "${WORK}/srv.log"
  ip netns exec "${NS_C}" "${BIN}" client "${IP_S}:18082" warm-nodelay >/dev/null 2>&1; sleep 1
  B=$(grep -ao 'SERVER_GAP_A_B=[0-9]*' "${WORK}/srv.log" | tail -1)
  echo "  R${R}: Nagle=${A} | NoDelay=${B}"
done

echo "=== FAILURE PATHS ==="
echo "--- F1: 连接被拒 ---"
ip netns exec "${NS_C}" "${BIN}" client "127.0.0.1:19999" warm; echo "F1_EXIT=$?"
echo "--- F2: 非法 mode ---"
ip netns exec "${NS_C}" "${BIN}" client "${IP_S}:18082" bogus; echo "F2_EXIT=$?"
echo "--- F3: 参数不足 ---"
"${BIN}" client; echo "F3_EXIT=$?"

echo "=== CONGESTION CONTROL: cubic -> reno -> 还原 ==="
echo "BEFORE=$(cat /proc/sys/net/ipv4/tcp_congestion_control)"
echo reno > /proc/sys/net/ipv4/tcp_congestion_control && echo "SWITCH_TO=$(cat /proc/sys/net/ipv4/tcp_congestion_control)"
echo "${CONG_ORIG}" > /proc/sys/net/ipv4/tcp_congestion_control && echo "RESTORED=$(cat /proc/sys/net/ipv4/tcp_congestion_control)"
echo "REQ_CWND_INIT=10MSS(RFC6928); cwnd 每条连接独立, ss -ti 可读活跃连接瞬时值"
echo "=== DONE TAG=${RUN_TAG} ==="
