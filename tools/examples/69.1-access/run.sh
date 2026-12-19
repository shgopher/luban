#!/usr/bin/env bash
# 跑原理版、MQTT 会话/保留实测、CoAP 实测，回显写到 raw/。
set -uo pipefail
cd "$(dirname "$0")"
M=luban691-mqtt
C=luban691-coap

run() { echo "\$ $*"; "$@" 2>&1; echo "rc=$?"; }

# ---------- raw/00-env.txt ----------
{
  echo '$ uname -srmo && nproc && free -m | head -1'
  uname -srmo; nproc; free -m | head -1
  echo '$ docker version --format "{{.Server.Version}}"'
  docker version --format '{{.Server.Version}}'
  echo '$ docker exec luban691-mqtt sh -c "mosquitto -h 2>&1 | head -1; apk info -v | grep -E \"^mosquitto\""'
  docker exec "$M" sh -c 'mosquitto -h 2>&1 | head -1; apk info -v 2>/dev/null | grep -E "^mosquitto"'
  echo '$ docker exec luban691-coap apk info -v | grep "^libcoap"'
  docker exec "$C" sh -c 'apk info -v 2>/dev/null | grep "^libcoap"'
  echo '$ docker images --format "{{.Repository}}:{{.Tag}}" | grep -E "^alpine:3.20$|^golang:1.24.5-alpine$"'
  docker images --format '{{.Repository}}:{{.Tag}}' | grep -E '^alpine:3\.20$|^golang:1\.24\.5-alpine$'
} > raw/00-env.txt 2>&1

# ---------- raw/01-principle.txt ----------
{
  echo '$ docker run --rm -v "$PWD/principle:/app" -w /app golang:1.24.5-alpine sh -c "go version && go run ."'
  docker run --rm -v "$PWD/principle:/app" -w /app golang:1.24.5-alpine sh -c 'go version && go run .' 2>&1
  echo "rc=$?"
} > raw/01-principle.txt 2>&1

# ---------- raw/02-mqtt-session.txt ----------
{
  echo '### 0. broker 版本'
  run docker exec "$M" mosquitto -h
  echo
  echo '### 1. 基础收发：订阅通配符 dev/+/temp，发布 dev/1001/temp'
  docker exec -d "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -t "dev/+/temp" -q 1 -v -C 1 -W 5 > /tmp/basic.out 2>&1'
  sleep 1
  run docker exec "$M" mosquitto_pub -h 127.0.0.1 -t dev/1001/temp -m '{"t":23.5}' -q 1
  sleep 1
  echo '$ cat /tmp/basic.out'; docker exec "$M" cat /tmp/basic.out 2>&1
  echo
  echo '### 2. clean session=false (-c)：设备离线期间发布 QoS 1，重连后补发'
  run docker exec "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -c -i gw-1001 -q 1 -t dev/1001/cmd -v -W 2'
  run docker exec "$M" mosquitto_pub -h 127.0.0.1 -t dev/1001/cmd -m '{"op":"reboot"}' -q 1
  run docker exec "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -c -i gw-1001 -q 1 -t dev/1001/cmd -v -W 2'
  echo
  echo '### 3. clean session=true（默认）：同样操作，重连后什么都收不到'
  run docker exec "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -i gw-2002 -q 1 -t dev/2002/cmd -v -W 2'
  run docker exec "$M" mosquitto_pub -h 127.0.0.1 -t dev/2002/cmd -m offline -q 1
  run docker exec "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -i gw-2002 -q 1 -t dev/2002/cmd -v -W 2'
  echo
  echo '### 4. QoS 0 + clean session=false：离线期间发布 QoS 0，重连收不到'
  run docker exec "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -c -i gw-q0 -q 0 -t dev/q0/cmd -v -W 2'
  run docker exec "$M" mosquitto_pub -h 127.0.0.1 -t dev/q0/cmd -m q0-offline -q 0
  run docker exec "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -c -i gw-q0 -q 0 -t dev/q0/cmd -v -W 2'
  echo
  echo '### 5. 对照：QoS 1 + clean session=false 能收到'
  run docker exec "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -c -i gw-q1 -q 1 -t dev/q1/cmd -v -W 2'
  run docker exec "$M" mosquitto_pub -h 127.0.0.1 -t dev/q1/cmd -m q1-offline -q 1
  run docker exec "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -c -i gw-q1 -q 1 -t dev/q1/cmd -v -W 2'
  echo
  echo '### 6. retain：新订阅者立刻拿到最后一条'
  run docker exec "$M" mosquitto_pub -h 127.0.0.1 -t dev/3003/state -m '{"on":true}' -q 1 -r
  run docker exec "$M" mosquitto_sub -h 127.0.0.1 -t dev/3003/state -C 1 -W 2 -v
} > raw/02-mqtt-session.txt 2>&1

# ---------- raw/03-coap.txt ----------
{
  echo '### 1. CON GET /time：协议行与收发的字节数（-v 9 的 DEBG 行只摘 netif/协议行）'
  echo '$ coap-client -m get -v 9 coap://127.0.0.1:5683/time 2>&1 | grep -E "v:1 |netif: (sent|recv)"'
  docker exec "$C" sh -c 'coap-client -m get -v 9 coap://127.0.0.1:5683/time' 2>&1 | grep -E 'v:1 |netif: (sent|recv)' || true
  echo
  echo '### 2. 不存在的资源：4.04 Not Found'
  run docker exec "$C" sh -c 'coap-client -m get -v 6 coap://127.0.0.1:5683/nope'
  echo
  echo '### 3. 对端没起服务（UDP 5684）：ICMP refused 与客户端 timeout'
  run docker exec "$C" sh -c 'coap-client -m get -B 3 -v 6 coap://127.0.0.1:5684/time'
  echo
  echo '### 4. Observe 订阅 2 秒：通知为 CON，客户端回 ACK；结束时发 Observe:1 退订'
  echo '$ timeout 4 coap-client -m get -s 2 -v 9 coap://127.0.0.1:5683/time 2>&1 | grep -E "v:1 |netif: (sent|recv)|timeout"'
  docker exec "$C" sh -c 'timeout 4 coap-client -m get -s 2 -v 9 coap://127.0.0.1:5683/time' 2>&1 | grep -E 'v:1 |netif: (sent|recv)|timeout' || true
} > raw/03-coap.txt 2>&1

echo "run done: raw/00-env.txt raw/01-principle.txt raw/02-mqtt-session.txt raw/03-coap.txt"