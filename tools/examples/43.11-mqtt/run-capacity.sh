#!/usr/bin/env bash
# 容量压测：慢速建连，边压边采 broker 内存，看"能装多少"和"每条多少".
#
# 用法：./run-capacity.sh <连接数> <建连速率/s> <重连速率/s> <保持秒数>
#
# 为什么用 host 网络：走 macOS 的端口映射时，容器流量经 Docker Desktop 的用户态代理，
# 代理自己会先撞到宿主机的 fd 上限（本机 kern.maxfiles 30720），压不到六万以上。
# broker 和压测端同在 host 网络里，只测 broker 自己的账。
set -euo pipefail

N=${1:-100000}
RATE=${2:-800}
RRATE=${3:-200}
HOLD=${4:-300}
IMG_BROKER=docker.m.daocloud.io/emqx/emqx:5.8.4
IMG_CLIENT=docker.m.daocloud.io/library/alpine:3.20

cd "$(dirname "$0")"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/load-linux ./production/load

# 压测端和 broker 同处一个网络栈，这些参数两边共用：
#   ip_local_port_range：一个源 IP 能用多少个源端口。容器默认只有 55000-65535 一万个。
#   tcp_rmem/tcp_wmem：调小，否则十万条回环连接的内核缓冲就把 4GB 虚拟机的内存吃光。
docker run --rm --privileged --network host "$IMG_CLIENT" sh -c '
  sysctl -w net.ipv4.ip_local_port_range="1024 65535" >/dev/null
  sysctl -w net.core.somaxconn=65535 net.ipv4.tcp_max_syn_backlog=65535 >/dev/null
  sysctl -w net.ipv4.tcp_rmem="4096 8192 65536" net.ipv4.tcp_wmem="4096 8192 65536" >/dev/null
' && echo "网络参数已调（端口范围/backlog/缓冲）"

rss() { docker exec emqx sh -c 'grep VmRSS /proc/1/status' 2>/dev/null | awk '{print $2}'; }

docker rm -f emqx >/dev/null 2>&1 || true
docker run -d --name emqx --network host --ulimit nofile=1048576:1048576 "$IMG_BROKER" >/dev/null
for _ in $(seq 1 40); do docker exec emqx emqx ctl status >/dev/null 2>&1 && break; sleep 1; done
sleep 5
BASE=$(rss)
echo "空载 broker VmRSS: $((BASE/1024)) MB"

docker run --rm --network host --ulimit nofile=1048576:1048576 \
  -v /tmp/load-linux:/load:ro "$IMG_CLIENT" \
  /load -broker 127.0.0.1:1883 -n "${N}" -rate "${RATE}" -rrate "${RRATE}" \
  -keepalive 300s -srcip 4 -hold "${HOLD}s" > /tmp/load-capacity.log 2>&1 &
LOADPID=$!

echo "秒,在线,broker_VmRSS_MB,每连接增量KB"
for t in $(seq 15 15 "$HOLD"); do
  sleep 15
  ON=$(grep -o '在线 *[0-9]*' /tmp/load-capacity.log | tail -1 | awk '{print $2}')
  R=$(rss)
  if [ -n "${R:-}" ] && [ "${ON:-0}" -gt 0 ]; then
    echo "$t,${ON},$((R/1024)),$(( (R-BASE)/1024/ON ))"
  else
    echo "$t,${ON:-0},-,-"   # 这一行读不到，通常是压测机自己先撑不住了
  fi
done
wait $LOADPID || true
echo "== 压测端总结 =="
tail -3 /tmp/load-capacity.log
