#!/usr/bin/env bash
# 连：一条命令走完 CONNECT → CONNACK → PUBLISH → PUBACK，再看 broker 侧怎么记这条连接。
set -u
H=127.0.0.1
P=1883
NAME=mqtt690

step() { printf '\n\n======== %s ========\n\n' "$*"; }
cmd()  { printf '$ %s\n' "$*"; eval "$@" 2>&1; }

step "连：客户端视角（-d 打印每一帧）"
cmd "mosquitto_pub -h $H -p $P -i probe-1 -t home/room1/cmd -m 'hello' -q 1 -d"

step "连：broker 视角（谁连着、用什么协议版本）"
# 起一个临时订阅端，等 2 秒让它完成 CONNECT/SUBSCRIBE（1 核机器上给足时间）
timeout 30 mosquitto_sub -h $H -p $P -i probe-2 -t 'home/+/temp' -q 1 -d > /tmp/probe2.txt 2>&1 &
P2=$!
sleep 2
cmd "docker exec $NAME emqx_ctl listeners | head -9"
cmd "docker exec $NAME emqx_ctl clients list | grep probe-2"
kill "$P2" 2>/dev/null || true