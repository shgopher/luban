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
cmd "docker exec $NAME emqx_ctl listeners | head -9"
( timeout 4 mosquitto_sub -h $H -p $P -i probe-2 -t 'home/+/temp' -q 1 > /dev/null 2>&1 & )
sleep 0.6
cmd "docker exec $NAME emqx_ctl clients list | head -2"
