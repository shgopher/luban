#!/usr/bin/env bash
# 装 → 起 → 连 → 验 1–5。输出即正文引用的回显，全部来自真实执行。
set -u
H=127.0.0.1
P=1883
NAME=mqtt690
DEV=./device/device

step() { printf '\n\n======== %s ========\n\n' "$*"; }
cmd()  { printf '$ %s\n' "$*"; eval "$@" 2>&1; }

step "起：容器在跑，节点报 started"
cmd "docker ps --filter name=$NAME --format '{{.Names}} {{.Status}} {{.Ports}}'"
cmd "docker exec $NAME emqx_ctl status"

step "连：broker 自报版本、uptime、dashboard 健康检查"
cmd "docker exec $NAME emqx_ctl broker | head -4"
cmd "curl -s --noproxy '*' -w ' http=%{http_code}\\n' http://$H:18083/status"
cmd "ss -lntp | grep -E '1883|18083'"

step "验 1：QoS 0 / 1 / 2 在报文层的差别"
rm -f /tmp/q*.txt
( timeout 6 mosquitto_sub -h $H -p $P -i sub-q2 -t 'home/+/temp' -q 2 -v -d > /tmp/q_sub2.txt 2>&1 & )
sleep 1
cmd "mosquitto_pub -h $H -p $P -i pub-q0 -t home/room1/temp -m '26.5' -q 0 -d"
cmd "mosquitto_pub -h $H -p $P -i pub-q1 -t home/room2/temp -m '27.1' -q 1 -d"
cmd "mosquitto_pub -h $H -p $P -i pub-q2 -t home/room3/temp -m '28.4' -q 2 -d"
sleep 1.2
echo '--- 订阅端（qos2）收到的三帧 ---'
cmd "cat /tmp/q_sub2.txt"

step "验 2：QoS 取小——订阅 qos0 时，qos2 的发布被降级"
rm -f /tmp/q_min.txt
( timeout 4 mosquitto_sub -h $H -p $P -i sub-q0 -t 'home/+/temp' -q 0 -d > /tmp/q_min.txt 2>&1 & )
sleep 1
cmd "mosquitto_pub -h $H -p $P -i pub-q2b -t home/room1/temp -m 'q2-to-q0' -q 2"
sleep 2
cmd "grep -E 'PUBLISH|SUBACK' /tmp/q_min.txt"

step "验 3：通配符 + 与 #——同一批主题，两种过滤器命中不同"
rm -f /tmp/w_plus.txt /tmp/w_hash.txt
( timeout 5 mosquitto_sub -h $H -p $P -i w-plus -t 'home/+/temp' -q 0 -v > /tmp/w_plus.txt 2>&1 & )
( timeout 5 mosquitto_sub -h $H -p $P -i w-hash -t 'home/#' -q 0 -v > /tmp/w_hash.txt 2>&1 & )
sleep 1
cmd "mosquitto_pub -h $H -p $P -i pub-w1 -t home/room1/temp -m 'level3-hit'"
cmd "mosquitto_pub -h $H -p $P -i pub-w2 -t home/room1/temp/raw -m 'level4-miss-plus'"
cmd "mosquitto_pub -h $H -p $P -i pub-w3 -t home -m 'parent-level'"
sleep 2
echo '--- home/+/temp ---'
cmd "cat /tmp/w_plus.txt"
echo '--- home/# ---'
cmd "cat /tmp/w_hash.txt"

step "验 4：保留消息——订阅者连上就拿到，不等新发布"
cmd "mosquitto_pub -h $H -p $P -i pub-ret -t home/room1/status -m 'online' -q 1 -r"
cmd "timeout 3 mosquitto_sub -h $H -p $P -i sub-ret -t 'home/room1/status' -q 1 -v -C 1"
cmd "mosquitto_pub -h $H -p $P -i pub-ret2 -t home/room1/status -n -q 1 -r"
cmd "timeout 3 mosquitto_sub -h $H -p $P -i sub-ret2 -t 'home/room1/status' -q 1 -v -C 1 -W 2; echo exit=\$?"

step "验 5：遗嘱——kill -9 触发，正常退出不触发"
rm -f /tmp/will9.txt /tmp/will10.txt
cmd "mosquitto_pub -h $H -p $P -i pub-clr -t 'home/room9/status' -n -r"
( timeout 9 mosquitto_sub -h $H -p $P -i mon-9 -t 'home/room9/status' -v > /tmp/will9.txt 2>&1 & )
( timeout 9 mosquitto_sub -h $H -p $P -i mon-10 -t 'home/room10/status' -v > /tmp/will10.txt 2>&1 & )
sleep 1
mosquitto_sub -h $H -p $P -i dev-room9 -t 'home/room9/cmd' -q 1 -v \
  --will-topic 'home/room9/status' --will-payload 'offline' --will-qos 1 > /tmp/dev9.txt 2>&1 &
D9=$!
mosquitto_sub -h $H -p $P -i dev-room10 -t 'home/room10/cmd' -q 1 -v \
  --will-topic 'home/room10/status' --will-payload 'offline' --will-qos 1 > /tmp/dev10.txt 2>&1 &
D10=$!
sleep 1.5
cmd "mosquitto_pub -h $H -p $P -i pub-cmd -t home/room9/cmd -m 'reboot' -q 1"
cmd "mosquitto_pub -h $H -p $P -i pub-cmd2 -t home/room10/cmd -m 'reboot' -q 1"
sleep 0.8
echo '--- 两台设备收到的命令 ---'
cmd "cat /tmp/dev9.txt /tmp/dev10.txt"
cmd "kill -9 $D9"
cmd "kill -TERM $D10"
sleep 2
echo '--- room9（kill -9 异常掉线）---'
cmd "cat /tmp/will9.txt"
echo '--- room10（SIGTERM 正常断开）---'
cmd "cat /tmp/will10.txt"

step "验 6：Go 客户端 + 持久会话——离线三条命令，重连补齐"
cmd "cd device && go build -o device . && cd .."
cmd "$DEV -mode sub -id dev-keep3 -topic home/room3/cmd -idle 1s"
cmd "$DEV -mode pub  -id pub-go1 -topic home/room3/cmd -msg cmd-1 | tail -1"
cmd "$DEV -mode pub  -id pub-go2 -topic home/room3/cmd -msg cmd-2 | tail -1"
cmd "$DEV -mode pub  -id pub-go3 -topic home/room3/cmd -msg cmd-3 | tail -1"
echo '--- 重连：clean=false，补发 3 条 ---'
cmd "$DEV -mode sub -id dev-keep3 -topic home/room3/cmd -idle 2s"
echo '--- 对照：clean=true，同样离线发 1 条，重连 0 条 ---'
cmd "$DEV -mode sub -id dev-drop3 -topic home/room4/cmd -clean -idle 1s"
cmd "$DEV -mode pub -id pub-go4 -topic home/room4/cmd -msg cmd-1 | tail -1"
cmd "$DEV -mode sub -id dev-drop3 -topic home/room4/cmd -clean -idle 2s"
echo '--- EMQX 5.8 默认会话参数 ---'
cmd "docker exec $NAME emqx_ctl conf show mqtt | grep -E 'session_expiry_interval|max_mqueue_len|mqueue_store_qos0'"
