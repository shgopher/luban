#!/usr/bin/env bash
# 重连风暴实验：N 台设备全部在线后，broker 重启一次，看它们怎么回来。
#
# 用法：
#   ./run-storm.sh 0      # 设备不留退避：一断立刻重拨（最常见的固件写法）
#   ./run-storm.sh 500    # 设备按 500 条/秒 排队重连
#
# 唯一变量是"重连要不要排队"；设备数、broker、机器都相同。
# 压测端用 4 个源 IP：单机只有一个源 IP 时，可用端口只有 6 万个，
# 一轮风暴的 TIME_WAIT 就能把端口吃光，测出来的就成了压测机的账。
set -euo pipefail

RRATE=${1:-0}
N=${N:-20000}
RAMP=${RAMP:-300}   # 首次建连速率：取"这台机器能稳定吃下"的速度，避免开机就自我放大
NET=mqttnet
IMG_BROKER=docker.m.daocloud.io/emqx/emqx:5.8.4
IMG_CLIENT=docker.m.daocloud.io/library/alpine:3.20

cd "$(dirname "$0")"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/load-linux ./production/load

online() { grep -o '在线 *[0-9]*' /tmp/storm.log | tail -1 | awk '{print $2}'; }
fails()  { grep -o '累计失败 *[0-9]*' /tmp/storm.log | tail -1 | awk '{print $2}'; }

echo "== 1. 干净 broker + ${N} 台设备（建连 ${RAMP}/s，重连限速 ${RRATE}/s）=="
docker rm -f emqx >/dev/null 2>&1 || true
# broker 与压测端同处 host 网络：不经过 macOS 的端口映射，只测 broker 自己的账
docker run -d --name emqx --network host --ulimit nofile=1048576:1048576 "$IMG_BROKER" >/dev/null
for _ in $(seq 1 40); do docker exec emqx emqx ctl status >/dev/null 2>&1 && break; sleep 1; done
sleep 4

docker run --rm --network host --ulimit nofile=1048576:1048576 \
  -v /tmp/load-linux:/load:ro "$IMG_CLIENT" \
  /load -broker 127.0.0.1:1883 -n "$N" -rate "$RAMP" -rrate "$RRATE" \
  -keepalive 60s -srcip 4 -hold 180s > /tmp/storm.log 2>&1 &

echo "== 2. 等设备全部上线 =="
for _ in $(seq 1 60); do
  [ "$(online)" -ge $((N*95/100)) ] 2>/dev/null && break
  sleep 5
done
BEFORE=$(online)
echo "重启前在线：${BEFORE}（累计失败 $(fails)）"

echo "== 3. 重启 broker，设备同时掉线 =="
T0=$(date +%s)
docker restart emqx >/dev/null
for _ in $(seq 1 60); do docker exec emqx emqx ctl status >/dev/null 2>&1 && break; sleep 1; done
T1=$(date +%s)
echo "broker 从停到能连：$((T1-T0)) 秒"

echo "== 4. 设备回流（每 5 秒：在线 / 累计失败）=="
echo "秒,在线,失败累计"
RECOVER=""
for t in $(seq 5 5 90); do
  sleep 5
  ON=$(online); F=$(fails)
  echo "$((t+T1-T0)),${ON:-0},${F:-0}"
  if [ -z "$RECOVER" ] && [ "${ON:-0}" -ge $((BEFORE*95/100)) ]; then
    RECOVER=$((t+T1-T0))
    echo "→ 回到重启前水平用时：${RECOVER} 秒（其中 broker 启动 $((T1-T0)) 秒）"
  fi
done

echo "== 5. broker 侧的关闭原因（idle_timeout = 握手排队太久被踢）=="
docker exec emqx emqx ctl listeners 2>/dev/null | sed -n '1,9p'
docker logs emqx 2>&1 | grep -oE 'alarm_is_activated, message: <<"[^"]+"' | sort | uniq -c || true
grep -E "^总结" /tmp/storm.log || true
docker rm -f emqx >/dev/null
