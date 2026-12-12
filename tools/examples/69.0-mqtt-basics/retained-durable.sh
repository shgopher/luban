#!/usr/bin/env bash
# 保留消息默认存内存（storage_type=ram），容器一重启就丢。
# 另起一台容器把它改成 disc，做同样的事，对比能否跨重启。
set -u
NAME=mqtt690d
VOL=mqtt690d-data
H=127.0.0.1
P=11883

step() { printf '\n\n======== %s ========\n\n' "$*"; }
cmd()  { printf '$ %s\n' "$*"; eval "$@" 2>&1; }

docker rm -f "$NAME" >/dev/null 2>&1
docker volume rm "$VOL" >/dev/null 2>&1

step "起一台 storage_type=disc 的容器（端口用 11883，不占 1883）"
cmd "docker run -d --name $NAME -p $H:$P:1883 -e EMQX_NODE__NAME=emqx@127.0.0.1 -e EMQX_RETAINER__BACKEND__STORAGE_TYPE=disc -v $VOL:/opt/emqx/data emqx/emqx:5.8.4"
for _ in $(seq 1 90); do docker exec "$NAME" emqx_ctl status >/dev/null 2>&1 && break; sleep 1; done
cmd "docker exec $NAME emqx_ctl conf show retainer | grep -E 'storage_type|type'"

step "写一条 retained，读一次确认在"
cmd "mosquitto_pub -h $H -p $P -i d-pre -t home/room1/status -m 'online-disc' -q 1 -r"
cmd "timeout 4 mosquitto_sub -h $H -p $P -i d-chk1 -t 'home/room1/status' -q 1 -v -C 1"

step "优雅停止再起，再读一次"
cmd "docker stop -t 30 $NAME >/dev/null; docker start $NAME >/dev/null"
for _ in $(seq 1 90); do docker exec "$NAME" emqx_ctl status >/dev/null 2>&1 && break; sleep 1; done
cmd "docker exec $NAME emqx_ctl status"
cmd "timeout 6 mosquitto_sub -h $H -p $P -i d-chk2 -t 'home/room1/status' -q 1 -v -C 1"

step "退：删容器与卷"
cmd "docker rm -f $NAME >/dev/null; docker volume rm $VOL >/dev/null; echo cleaned"
