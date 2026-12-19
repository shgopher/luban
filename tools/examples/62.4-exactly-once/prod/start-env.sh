#!/bin/bash
set -e
NET=luban624-net
docker network create $NET >/dev/null 2>&1 || true
docker rm -f luban624-kafka luban624-jm luban624-tm >/dev/null 2>&1 || true
docker run -d --name luban624-kafka --network $NET --hostname kafka \
  -e KAFKA_HEAP_OPTS="-Xmx384m -Xms384m" \
  -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
  -e KAFKA_LISTENERS=PLAINTEXT://:9092,CONTROLLER://:9093 \
  -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://kafka:9092 \
  -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@kafka:9093 \
  -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
  -e KAFKA_INTER_BROKER_LISTENER_NAME=PLAINTEXT \
  -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
  -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
  -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
  -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 \
  -e KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS=0 \
  apache/kafka:3.7.0 >/dev/null
FP='jobmanager.rpc.address: flink-jm
jobmanager.memory.process.size: 640m
taskmanager.memory.process.size: 1024m
taskmanager.numberOfTaskSlots: 2
state.checkpoints.dir: file:///opt/flink/checkpoints
execution.checkpointing.externalized-checkpoint-retention: RETAIN_ON_CANCELLATION
restart-strategy: fixed-delay
restart-strategy.fixed-delay.attempts: 10
restart-strategy.fixed-delay.delay: 3s'
docker run -d --name luban624-jm --network $NET --hostname flink-jm -p 18081:8081 \
  -e JOB_MANAGER_RPC_ADDRESS=flink-jm -e FLINK_PROPERTIES="$FP" \
  -v /tmp/luban624/checkpoints:/opt/flink/checkpoints \
  luban624-flink:1.18.1 jobmanager >/dev/null
docker run -d --name luban624-tm --network $NET --hostname flink-tm \
  -e JOB_MANAGER_RPC_ADDRESS=flink-jm -e FLINK_PROPERTIES="$FP" \
  -v /tmp/luban624/checkpoints:/opt/flink/checkpoints \
  luban624-flink:1.18.1 taskmanager >/dev/null
# 等 Kafka 与 Flink 就绪
for i in $(seq 1 40); do
  docker exec luban624-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:9092 --list >/dev/null 2>&1 && break
  sleep 2
done
for i in $(seq 1 30); do
  curl -sf localhost:18081/overview | grep -q '"slots-available":2' && break
  sleep 2
done
for t in eo-src eo-out eo-src-r eo-out-r eo-src-alo eo-out-alo eo-src-badtimeout eo-out-badtimeout; do
  docker exec luban624-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:9092 \
    --create --if-not-exists --topic $t --partitions 1 --replication-factor 1 >/dev/null
done
curl -s localhost:18081/overview; echo
