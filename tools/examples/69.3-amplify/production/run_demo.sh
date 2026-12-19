#!/bin/sh
# 69.3 生产版演示：在 mosquitto 2.0.18 上验共享订阅、$SYS 指标、三条失败路径与配置回滚。
# 前置：容器 luban693 已按 mosquitto.conf 在 1883 起好 broker；本目录已 docker cp 到容器 /work。
# 跑法：docker exec luban693 sh /work/run_demo.sh
H=127.0.0.1

echo "== 0. 版本 =="
mosquitto -h 2>&1 | head -1

echo "== 1. 可验：共享订阅 2 个实例，8 条命令 4/4 分掉 =="
rm -f /tmp/gw1 /tmp/gw2
mosquitto_sub -h $H -t '$share/gw/dev/+/cmd' -v >/tmp/gw1 2>&1 & p1=$!
mosquitto_sub -h $H -t '$share/gw/dev/+/cmd' -v >/tmp/gw2 2>&1 & p2=$!
sleep 1
i=1
while [ $i -le 8 ]; do mosquitto_pub -h $H -t dev/1001/cmd -m "m$i"; i=$((i + 1)); done
sleep 1
kill $p1 $p2 2>/dev/null
echo "网关-1：$(wc -l </tmp/gw1) 条"; cat /tmp/gw1
echo "网关-2：$(wc -l </tmp/gw2) 条"; cat /tmp/gw2

echo "== 2. 可验：broker 级指标（容量规划的输入） =="
sleep 11   # 等一个 sys_interval 刷新周期：$SYS 是周期发布，刚发完就读会拿到旧值
echo -n "publish/messages/received = "; mosquitto_sub -h $H -t '$SYS/broker/publish/messages/received' -C 1 -W 15
echo -n "publish/messages/sent = "; mosquitto_sub -h $H -t '$SYS/broker/publish/messages/sent' -C 1 -W 15
echo -n "load/messages/received/1min = "; mosquitto_sub -h $H -t '$SYS/broker/load/messages/received/1min' -C 1 -W 15

echo "== 3. 失败路径 A：漏写 \$share/，两个网关都收到全部 8 条 =="
rm -f /tmp/d1 /tmp/d2
mosquitto_sub -h $H -t 'dev/+/cmd' -v >/tmp/d1 2>&1 & p1=$!
mosquitto_sub -h $H -t 'dev/+/cmd' -v >/tmp/d2 2>&1 & p2=$!
sleep 1
i=1
while [ $i -le 8 ]; do mosquitto_pub -h $H -t dev/1001/cmd -m "m$i"; i=$((i + 1)); done
sleep 1
kill $p1 $p2 2>/dev/null
echo "网关-1：$(wc -l </tmp/d1) 条，网关-2：$(wc -l </tmp/d2) 条，合计 $(( $(wc -l </tmp/d1) + $(wc -l </tmp/d2) )) 次投递（应为 8）"

echo "== 4. 失败路径 B：主题多一层，网关一条也收不到 =="
rm -f /tmp/gw3
mosquitto_sub -h $H -t '$share/gw/dev/+/cmd' -v >/tmp/gw3 2>&1 & p1=$!
sleep 1
i=1
while [ $i -le 8 ]; do mosquitto_pub -h $H -t dev/1001/cmd/ack -m "m$i" -q 0; i=$((i + 1)); done
sleep 1
kill $p1 2>/dev/null
echo "网关收到：$(wc -l </tmp/gw3) 条（发布到了 dev/1001/cmd/ack，订阅的是 dev/+/cmd）"

echo "== 5. 失败路径 C：sys_interval 0 让 \$SYS 静默 =="
mosquitto -c /work/mosquitto.conf.nosys >/tmp/bad.log 2>&1 & pb=$!
sleep 1
mosquitto_sub -h $H -p 1884 -t '$SYS/broker/version' -C 1 -W 5 2>&1
echo "退出码=$?"

echo "== 6. 可退：切回上一版配置重启该实例，指标恢复 =="
kill $pb
sleep 1
mosquitto -c /work/mosquitto.conf.recover >/tmp/recover.log 2>&1 & pr=$!
sleep 1
mosquitto_sub -h $H -p 1884 -t '$SYS/broker/version' -C 1 -W 15 2>&1
echo "退出码=$?"
kill $pr 2>/dev/null