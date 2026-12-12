#!/bin/bash
# 43.8 演示环境的四个容器。与 43.7 的 RocketMQ 复用（rmq437-ns / rmq437-broker，
# 起法见 ../43.7-delay-timer），Kafka / RabbitMQ / NATS 用本节专属容器与端口。
set -euo pipefail

# Kafka 3.7.0（KRaft 单节点），宿主端口 19593
if [ -z "$(docker ps -q -f name=^luban438-kafka$)" ]; then
  docker run -d --name luban438-kafka -p 19593:19593 \
    -e KAFKA_PROCESS_ROLES=broker,controller \
    -e KAFKA_NODE_ID=1 \
    -e KAFKA_LISTENERS=PLAINTEXT://:19593,CONTROLLER://:19594 \
    -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://127.0.0.1:19593 \
    -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
    -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
    -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@127.0.0.1:19594 \
    -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
    -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
    -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 \
    -e KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS=0 \
    apache/kafka:3.7.0
fi

# RabbitMQ 3.13，宿主端口 15673，账号密码 luban/luban
if [ -z "$(docker ps -q -f name=^luban438-rabbit$)" ]; then
  docker run -d --name luban438-rabbit -p 15673:5672 \
    -e RABBITMQ_DEFAULT_USER=luban -e RABBITMQ_DEFAULT_PASS=luban \
    rabbitmq:3.13-alpine
fi

# NATS 2.10，开 JetStream，宿主端口 4222
if [ -z "$(docker ps -q -f name=^luban438-nats$)" ]; then
  docker run -d --name luban438-nats -p 4222:4222 nats:2.10-alpine -js
fi

# RocketMQ 5.3.1 单节点（与 43.7 共用）：确保 broker 在跑，并把回查间隔临时调成 5 秒
if [ -z "$(docker ps -q -f name=^rmq437-broker$)" ]; then
  echo "需要先起 RocketMQ（见 ../43.7-delay-timer/README）：rmq437-ns 与 rmq437-broker" >&2
  exit 1
fi
# 建演示 topic（幂等：存在则跳过）
docker exec luban438-kafka /opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server 127.0.0.1:19593 --create --topic orders-438 \
  --partitions 6 --replication-factor 1 2>/dev/null || true
docker exec luban438-kafka /opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server 127.0.0.1:19593 --create --topic bench-438 \
  --partitions 6 --replication-factor 1 2>/dev/null || true
docker exec rmq437-broker /home/rocketmq/rocketmq-5.3.1/bin/mqadmin updateTopic \
  -n rmq437-ns:9876 -c DefaultCluster -t tx-438 -r 4 -w 4 >/dev/null 2>&1 || true
docker exec rmq437-broker /home/rocketmq/rocketmq-5.3.1/bin/mqadmin updateTopic \
  -n rmq437-ns:9876 -c DefaultCluster -t delay-438 -r 4 -w 4 >/dev/null 2>&1 || true
docker exec rmq437-broker /home/rocketmq/rocketmq-5.3.1/bin/mqadmin updateTopic \
  -n rmq437-ns:9876 -c DefaultCluster -t bench-438 -r 4 -w 4 >/dev/null 2>&1 || true

echo "演示环境就绪：kafka=19593 rabbitmq=15673 nats=4222 rocketmq=9876"
