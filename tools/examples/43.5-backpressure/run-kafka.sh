#!/usr/bin/env bash
# 43.5 积压与背压：Kafka 3.7.0 上的两组实验。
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
# 两组实验的输入完全一样：同一个主题结构（3 分区）、3 万条消息、
# 每条处理 5 毫秒、跑到第 12 秒用 SIGKILL 硬杀。区别只有两处：
#   naive：拉到记录就提交位点，再塞进进程内无界队列慢慢处理
#   pause：处理完才标记位点，在途超过 500 条就 PauseFetchTopics 停拉
set -uo pipefail
cd "$(dirname "$0")"
export GOFLAGS=-mod=mod

BS=127.0.0.1:19093
CONTAINER=luban432-kafka
S=$(date +%H%M%S)
K() { docker exec "$CONTAINER" "/opt/kafka/bin/$1" --bootstrap-server $BS "${@:2}"; }
newtopic() { K kafka-topics.sh --create --topic "$1" --partitions "$2" >/dev/null; sleep 1; }
grouplag() { K kafka-consumer-groups.sh --describe --group "$1" 2>/dev/null | grep -E "^(GROUP|$1)" ; }

echo "== 环境 =="
docker exec "$CONTAINER" sh -c 'echo -n "Kafka: "; ls /opt/kafka/libs | grep -oE "^kafka_[0-9.]+-[0-9.]+" | head -1'
go version
grep -E "franz-go|kadm" go.mod

echo
echo "== 1. 造积压：3 万条、3000 条/秒、3 个分区 =="
T1="t-naive-$S"; G1="g-naive-$S"; newtopic "$T1" 3
go run ./kafka -mode produce -topic "$T1" -n 30000 -rate 3000
echo "--- 每个分区的末尾位点（3 个分区各 1 万条）---"
K kafka-get-offsets.sh --topic "$T1" | awk -F: '{print "  partition " $2 " -> " $3}'

echo
echo "== 2. naive：收到就提交位点，再把记录塞进内存队列 =="
go run ./kafka -mode naive -topic "$T1" -group "$G1" -kill-after 12s -proc 5
echo "--- 进程刚被硬杀，broker 记录的位点与 lag（这就是监控大盘看到的数）---"
grouplag "$G1"
echo
echo "--- 同一个组重启，能拿回多少条 ---"
go run ./kafka -mode drain -topic "$T1" -group "$G1" -proc 1 -max 25s

echo
echo "== 3. 对照组：同样的输入，改成“处理完才提交 + 在途超限就停拉” =="
T2="t-pause-$S"; G2="g-pause-$S"; newtopic "$T2" 3
go run ./kafka -mode produce -topic "$T2" -n 30000 -rate 3000
go run ./kafka -mode pause -topic "$T2" -group "$G2" -kill-after 12s -proc 5 -workers 8 -inflight 500
echo "--- 进程刚被硬杀，broker 记录的位点与 lag ---"
grouplag "$G2"
echo
echo "--- 同一个组重启，能拿回多少条 ---"
go run ./kafka -mode drain -topic "$T2" -group "$G2" -proc 0 -max 120s
