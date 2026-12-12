#!/usr/bin/env bash
# 五条真实失败路径：端口没起、通配符写错、$SYS 被拒、报文超限、clientId 重复。
set -u
H=127.0.0.1
P=1883
NAME=mqtt690
DEV=./device/device

step() { printf '\n\n======== %s ========\n\n' "$*"; }
cmd()  { printf '$ %s\n' "$*"; eval "$@" 2>&1; }
cmdx() { printf '$ %s\n' "$*"; eval "$@" 2>&1; printf '[exit=%d]\n' $?; }

step "失败 1：连错端口（服务没起 / 端口写错）"
cmdx "mosquitto_pub -h $H -p 1884 -i f1 -t home/room1/cmd -m x"

step "失败 2：通配符写错——# 必须独占一层且在末尾"
cmdx "timeout 3 mosquitto_sub -h $H -p $P -i f2 -t 'home/room#' -q 1"

step "失败 3：订阅 broker 自己的指标主题 \$SYS，被 ACL 拒"
cmdx "timeout 4 mosquitto_sub -h $H -p $P -i f3 -t '\$SYS/brokers/+/version' -C 1 -W 3 -v"

step "失败 4：报文超过 broker 上限（默认 1 MB）"
cmd "python3 -c \"open('/tmp/big.txt','w').write('x'*1500000)\""
cmd "ls -l /tmp/big.txt"
echo '--- 3.1.1 客户端：发出去，然后只看到 connection lost（broker 不给原因）---'
cmdx "mosquitto_pub -h $H -p $P -i f4a -t home/room1/cmd -f /tmp/big.txt -q 1"
echo '--- MQTT 5 客户端：CONNACK 里带 Maximum Packet Size，客户端自己就不发 ---'
cmdx "mosquitto_pub -h $H -p $P -V mqttv5 -i f4b -t home/room1/cmd -f /tmp/big.txt -q 1 -d"

step "失败 5：同一个 clientId 两个连接——后来者顶掉前者"
cmd "cd device && go build -o device . && cd .."
( ./$DEV -mode sub -id dev-001 -idle 5s 2>&1 | while read -r l; do echo "$(date +%H:%M:%S) $l"; done > /tmp/kick1.txt & )
sleep 1.5
cmd "timeout 3 mosquitto_sub -h $H -p $P -i dev-001 -t 'x/#' -q 0 > /dev/null 2>&1"
sleep 4
echo '--- 先连上的那个设备的日志 ---'
cmd "cat /tmp/kick1.txt"
