#!/bin/bash
# 43.0 生产版一键起环境：拉镜像 → 起 KRaft 单节点容器 → 等就绪
# 用法：在装有 Docker 的 Linux/macOS 机器上执行 ./setup.sh
# 版本钉死：apache/kafka:4.3.2；堆 512m（适配小内存机器）
set -e

IMAGE=apache/kafka:4.3.2
NAME=kafka

echo "--- 拉（已存在则跳过）---"
docker pull "$IMAGE"

echo "--- 起 ---"
docker run -d --name $NAME -p 9092:9092 \
  -e KAFKA_NODE_ID=1 \
  -e KAFKA_PROCESS_ROLES=broker,controller \
  -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@localhost:9093 \
  -e KAFKA_LISTENERS=PLAINTEXT://:9092,CONTROLLER://:9093 \
  -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://localhost:9092 \
  -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
  -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
  -e KAFKA_INTER_BROKER_LISTENER_NAME=PLAINTEXT \
  -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
  -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
  -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 \
  -e KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS=0 \
  -e KAFKA_HEAP_OPTS="-Xmx512m -Xms512m" \
  "$IMAGE"

echo "--- 等就绪（最多 60 秒）---"
for i in $(seq 1 12); do
  sleep 5
  if docker logs $NAME 2>&1 | grep -q "Kafka Server started"; then
    echo "就绪：Kafka Server started"
    docker exec $NAME /opt/kafka/bin/kafka-topics.sh --version
    exit 0
  fi
done
echo "60 秒内没等到 Kafka Server started，看日志排查：" >&2
docker logs $NAME 2>&1 | tail -20 >&2
exit 1
