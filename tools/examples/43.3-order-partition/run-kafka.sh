#!/usr/bin/env bash
# 43.3 顺序与分区：Kafka 3.7.0 上的六组实验。
#
# 前置：Kafka 3.7.0（KRaft 单节点）已在 127.0.0.1:19093 启动：
#   docker run -d --name luban432-kafka -p 19093:19093 \
#     -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
#     -e KAFKA_LISTENERS=PLAINTEXT://:19093,CONTROLLER://:19094 \
#     -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://127.0.0.1:19093 \
#     -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
#     -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
#     -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@127.0.0.1:19094 \
#     -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
#     -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
#     -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 \
#     apache/kafka:3.7.0
#
# 每次跑都用带时间戳的新 topic / 新消费组，避免历史位点干扰。
set -euo pipefail
cd "$(dirname "$0")"
export GOFLAGS=-mod=mod
BS=127.0.0.1:19093
CONTAINER=luban432-kafka
S=$(date +%H%M%S)

K() { docker exec "$CONTAINER" "/opt/kafka/bin/$1" --bootstrap-server $BS "${@:2}"; }
newtopic() { K kafka-topics.sh --create --topic "$1" --partitions "$2" >/dev/null; sleep 1; }
partcount() { K kafka-get-offsets.sh --topic "$1" | awk -F: '{print "  " $2 ": " $3}'; }

echo "== 环境 =="
docker exec "$CONTAINER" sh -c 'echo -n "Kafka 版本: "; ls /opt/kafka/libs | grep -oE "^kafka_[0-9.]+-[0-9.]+" | head -1'
go version

echo
echo "== 1. 倾斜：同一个 key 必须同分区，代价就是它一个人占一个分区 =="
T1="t-skew-$S"; newtopic "$T1" 4
go run ./kafka -mode skew -topic "$T1" -n 2000 -hotpct 0.7 -width 300
echo "--- 每个分区的消息条数（kafka-get-offsets.sh） ---"
partcount "$T1"
echo "--- 每个分区的文件字节数（kafka-log-dirs.sh，只留 size 字段） ---"
docker exec "$CONTAINER" /opt/kafka/bin/kafka-log-dirs.sh --bootstrap-server $BS --describe --topic-list "$T1" 2>/dev/null \
  | grep -oE '"partition":"[^"]+","size":[0-9]+' | sed 's/"partition":"//; s/","size":/ /; s/"//'

echo
echo "== 2. 扩容：同一个 key，扩容前后落在哪 =="
T2="t-grow-$S"; newtopic "$T2" 4
go run ./kafka -mode seq -topic "$T2" -key "order:1001" -n 3 -start 1
echo "--- 扩容前 ---"; go run ./kafka -mode verify -topic "$T2"
echo "--- kafka-topics.sh --alter --partitions 5 ---"
K kafka-topics.sh --alter --topic "$T2" --partitions 5
go run ./kafka -mode seq -topic "$T2" -key "order:1001" -n 1 -start 4
echo "--- 扩容后 ---"; go run ./kafka -mode verify -topic "$T2"

echo
echo "== 3. 映射变化率：200 个 key，扩容前后对比 =="
T3="t-map-$S"; newtopic "$T3" 4
go run ./kafka -mode map -topic "$T3" -n 200 -gen 1
K kafka-topics.sh --alter --topic "$T3" --partitions 5
go run ./kafka -mode map -topic "$T3" -n 200 -gen 2
go run ./kafka -mode mapread -topic "$T3" -n 200 | head -6
go run ./kafka -mode mapread -topic "$T3" -n 200 | tail -1

echo
echo "== 4. 消费端并发：同一分区，串行 vs 线程池 =="
T4="t-conc-$S"; newtopic "$T4" 1
go run ./kafka -mode seq -topic "$T4" -key "order:1001" -n 200
go run ./kafka -mode conc -topic "$T4" -n 200 -workers 1 -group "g-conc1-$S"
go run ./kafka -mode conc -topic "$T4" -n 200 -workers 8 -group "g-conc8-$S"

echo
echo "== 5. 可退的扩容姿势：停写 -> 追平 -> 扩分区 -> 恢复 =="
T5="t-mit-$S"; G5="g-mit-$S"; newtopic "$T5" 4
# 20 个订单，每个订单 10 个事件；用 order:1 .. order:20 做 key
for k in $(seq 1 20); do
  go run ./kafka -mode seq -topic "$T5" -key "order:$k" -n 10 -start 1 >/dev/null
done
go run ./kafka -mode count -topic "$T5" -group "$G5"
sleep 2  # 等自动提交位点
echo "--- 停写后看 LAG（全 0 才允许扩分区） ---"
K kafka-consumer-groups.sh --describe --group "$G5" | grep -E "(^GROUP|^$G5)"
K kafka-topics.sh --alter --topic "$T5" --partitions 5
go run ./kafka -mode seq -topic "$T5" -key "order:1" -n 1 -start 11 >/dev/null
echo "--- 扩容后再发 order:1 的第 11 个事件，看它去了哪 ---"
go run ./kafka -mode verify -topic "$T5" | head -2

echo
echo "== 6. 生产端重试：broker 停机 5 秒，400 条在停机窗口里发 =="
T6="t-blast-$S"; newtopic "$T6" 1
( docker pause "$CONTAINER" >/dev/null; sleep 5; docker unpause "$CONTAINER" >/dev/null ) &
sleep 0.5   # 先让暂停生效，生产端才会真的撞上停机窗口
go run ./kafka -mode blast -topic "$T6" -n 400 -noidem -inflight 5 -retries 200 -batchkb 1
wait
go run ./kafka -mode verify -topic "$T6"
