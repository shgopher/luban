#!/usr/bin/env bash
# 生产版第 1 段：真实 EMQX 上把 QoS、会话、离线队列三件事各跑一遍。
# 本机（macOS）直接连 -p 1883，输出全部是真回显。
#
# 用法：./run-mqtt.sh            # 结果同时存到 raw-emqx.txt
set -euo pipefail

NET=mqttnet
IMG=docker.m.daocloud.io/emqx/emqx:5.8.4
cd "$(dirname "$0")"

go build -o /tmp/pubsub ./production/pubsub

echo "== 起一个单节点 broker（1883 给 MQTT，18083 给控制台）=="
docker network create "$NET" >/dev/null 2>&1 || true
docker rm -f emqx >/dev/null 2>&1 || true
docker run -d --name emqx --network "$NET" -p 1883:1883 -p 18083:18083 "$IMG" >/dev/null
for _ in $(seq 1 40); do docker exec emqx emqx ctl status >/dev/null 2>&1 && break; sleep 1; done
docker exec emqx emqx ctl status
docker exec emqx emqx ctl listeners | sed -n '1,8p'

echo
echo "== broker 上和"会话、离线队列"直接相关的四个默认值 =="
docker exec emqx emqx ctl conf show mqtt |
  grep -E "max_mqueue_len|mqueue_store_qos0|session_expiry_interval|max_inflight|idle_timeout|keepalive_multiplier|max_qos_allowed"

echo
echo "== 1. 三种 QoS 的单条确认耗时（200 条，同一台机器）=="
for q in 0 1 2; do /tmp/pubsub -mode pub -clientid dev-pub -topic bench/temp -qos "$q" -count 200 | grep '^QoS'; done

echo
echo "== 2. 会话保留：clean=false 订阅读 QoS1，断开，离线发 3 条，再连回来 =="
/tmp/pubsub -mode sub -clientid dev-1001 -topic 'dev/1001/temp' -qos 1 -clean=false -wait 1s | sed -n "1,3p"
/tmp/pubsub -mode pub -clientid dev-pub -topic 'dev/1001/temp' -qos 1 -count 3 
echo "--- 重新连上 ---"
/tmp/pubsub -mode sub -clientid dev-1001 -topic 'dev/1001/temp' -qos 1 -clean=false -wait 3s

echo
echo "== 3. 会话丢弃：一样的三步，只把 clean 改成 true =="
/tmp/pubsub -mode sub -clientid dev-1002 -topic 'dev/1002/temp' -qos 1 -clean=true -wait 1s | sed -n "1,3p"
/tmp/pubsub -mode pub -clientid dev-pub -topic 'dev/1002/temp' -qos 1 -count 3 
echo "--- 重新连上 ---"
/tmp/pubsub -mode sub -clientid dev-1002 -topic 'dev/1002/temp' -qos 1 -clean=true -wait 3s

echo
echo "== 4. 反直觉：clean=false 时 QoS0 的离线消息也会补发（mqueue_store_qos0 默认 true）=="
/tmp/pubsub -mode sub -clientid dev-1003 -topic 'dev/1003/temp' -qos 0 -clean=false -wait 1s | sed -n "1,3p"
/tmp/pubsub -mode pub -clientid dev-pub -topic 'dev/1003/temp' -qos 0 -count 3 
echo "--- 重新连上 ---"
/tmp/pubsub -mode sub -clientid dev-1003 -topic 'dev/1003/temp' -qos 0 -clean=false -wait 2s | grep -E 'payload=|共收到'

echo
echo "== 5. 离线队列上限：离线期间发 1500 条，看补发多少、丢了哪一段 =="
/tmp/pubsub -mode sub -clientid dev-1004 -topic 'dev/1004/temp' -qos 1 -clean=false -wait 1s >/dev/null
/tmp/pubsub -mode pub -clientid dev-pub -topic 'dev/1004/temp' -qos 1 -count 1500 -payload m -seq | grep '^QoS'
/tmp/pubsub -mode sub -clientid dev-1004 -topic 'dev/1004/temp' -qos 1 -clean=false -wait 8s > /tmp/offline.log 2>&1
grep -c 'payload=' /tmp/offline.log | sed 's/^/补发条数：/'
echo -n "首条："; grep 'payload=' /tmp/offline.log | sed -n '1p' | grep -o 'm#[0-9]*'
echo -n "末条："; grep 'payload=' /tmp/offline.log | sed -n '$p' | grep -o 'm#[0-9]*'

echo
echo "== 收尾：删掉容器 =="
docker rm -f emqx >/dev/null
echo "done"
