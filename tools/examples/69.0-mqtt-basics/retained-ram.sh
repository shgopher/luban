#!/usr/bin/env bash
# 保留消息默认存在内存里：写一条、优雅停止再起，看它还在不在。
set -u
NAME=mqtt690
H=127.0.0.1
P=1883

step() { printf '\n\n======== %s ========\n\n' "$*"; }
cmd()  { printf '$ %s\n' "$*"; eval "$@" 2>&1; }
cmdx() { printf '$ %s\n' "$*"; eval "$@" 2>&1; printf '[exit=%d]\n' $?; }

step "存储后端是什么"
cmd "docker exec $NAME emqx_ctl conf show retainer | grep -E 'storage_type|type ='"

step "写一条 retained，读一次"
cmd "mosquitto_pub -h $H -p $P -i r-pre -t home/room1/status -m 'online-ram' -q 1 -r"
cmd "timeout 4 mosquitto_sub -h $H -p $P -i r-chk1 -t 'home/room1/status' -q 1 -v -C 1"

step "优雅停止（最多等 30 秒）再起"
cmd "docker stop -t 30 $NAME >/dev/null; docker start $NAME >/dev/null"
for _ in $(seq 1 90); do docker exec "$NAME" emqx_ctl status >/dev/null 2>&1 && break; sleep 1; done
cmd "docker exec $NAME emqx_ctl status"

step "再读同一主题：还在不在"
cmdx "timeout 8 mosquitto_sub -h $H -p $P -i r-chk2 -t 'home/room1/status' -q 1 -v -C 1 -W 3"
