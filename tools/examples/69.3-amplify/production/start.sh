#!/bin/sh
# 在远程 Ubuntu 24.04 的 Docker 上起一个 mosquitto 2.0.18 容器（仅验证用：允许匿名，生产必须开认证）。
# 用法：在宿主机执行 sh start.sh；容器名 luban693，监听 1883。
docker rm -f luban693 >/dev/null 2>&1 || true
docker run -d --name luban693 alpine:3.20 sh -c '
apk add --no-cache mosquitto mosquitto-clients >/dev/null 2>&1
cat > /tmp/m.conf <<EOF
listener 1883 0.0.0.0
allow_anonymous true
sys_interval 10
EOF
exec mosquitto -c /tmp/m.conf'
# 等 apk 装完、broker 起监听（首次约 10 秒）
sleep 10
docker exec luban693 mosquitto -h 2>&1 | head -1