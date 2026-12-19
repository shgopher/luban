#!/usr/bin/env bash
# 起两台容器：luban691-mqtt（mosquitto 2.0.18）与 luban691-coap（libcoap 4.3.4a）。
# 端口只绑 127.0.0.1，避免把实验 broker 暴露到公网。
set -euo pipefail

docker rm -f luban691-mqtt luban691-coap >/dev/null 2>&1 || true
docker network rm luban691-net >/dev/null 2>&1 || true
docker network create luban691-net >/dev/null

# 容器主进程是 sleep infinity：镜像装包只做一次，之后重启 broker 只需起停进程。
docker run -d --name luban691-mqtt --network luban691-net \
  -p 127.0.0.1:11883:1883 alpine:3.20 sleep infinity >/dev/null
docker exec luban691-mqtt sh -c '
set -e
apk add --no-cache mosquitto=2.0.18-r0 mosquitto-clients=2.0.18-r0 >/dev/null
mkdir -p /tmp/mosquitto
cat > /tmp/mosquitto.conf <<EOF
listener 1883 0.0.0.0
allow_anonymous true
persistence true
persistence_location /tmp/mosquitto/
log_dest stdout
log_type all
EOF
cp /tmp/mosquitto.conf /tmp/mosquitto.conf.bak
'
docker exec -d luban691-mqtt sh -c 'mosquitto -c /tmp/mosquitto.conf > /tmp/broker.log 2>&1'

docker run -d --name luban691-coap --network luban691-net \
  -p 127.0.0.1:15683:5683/udp alpine:3.20 sleep infinity >/dev/null
docker exec luban691-coap sh -c 'apk add --no-cache libcoap=4.3.4a-r0 >/dev/null'
docker exec -d luban691-coap sh -c 'coap-server -A 0.0.0.0 -p 5683 > /tmp/coap.log 2>&1'

# 等两个服务就绪，避免竞态。
for _ in $(seq 1 30); do
  if docker exec luban691-mqtt mosquitto_pub -h 127.0.0.1 -t _probe -m ok >/dev/null 2>&1; then break; fi
  sleep 0.5
done
for _ in $(seq 1 30); do
  if docker exec luban691-coap coap-client -m get -B 1 coap://127.0.0.1:5683/time >/dev/null 2>&1; then break; fi
  sleep 0.5
done
echo "setup ok"