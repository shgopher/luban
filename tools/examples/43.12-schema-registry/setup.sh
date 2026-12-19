#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
docker rm -f kafka-sr schema-registry43 >/dev/null 2>&1 || true
docker network rm sr43 >/dev/null 2>&1 || true
docker network create sr43 >/dev/null
KAFKA_IMAGE=apache/kafka:4.3.2
docker run -d --name kafka-sr --hostname kafka-sr --network sr43 -p 127.0.0.1:19292:19292 \
  -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
  -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@kafka-sr:9093 \
  -e KAFKA_LISTENERS=EXTERNAL://:19292,INTERNAL://:29092,CONTROLLER://:9093 \
  -e KAFKA_ADVERTISED_LISTENERS=EXTERNAL://localhost:19292,INTERNAL://kafka-sr:29092 \
  -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,INTERNAL:PLAINTEXT,EXTERNAL:PLAINTEXT \
  -e KAFKA_INTER_BROKER_LISTENER_NAME=INTERNAL -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
  -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
  -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 -e KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS=0 \
  -e KAFKA_HEAP_OPTS='-Xmx512m -Xms512m' "$KAFKA_IMAGE" >/dev/null
for t in $(seq 1 45); do
  if docker logs kafka-sr 2>&1 | grep -q 'Kafka Server started'; then break; fi
  sleep 1
done
docker run -d --name schema-registry43 --hostname schema-registry --network sr43 -p 18081:8081 \
  -e SCHEMA_REGISTRY_HOST_NAME=schema-registry \
  -e SCHEMA_REGISTRY_LISTENERS=http://0.0.0.0:8081 \
  -e SCHEMA_REGISTRY_KAFKASTORE_BOOTSTRAP_SERVERS=PLAINTEXT://kafka-sr:29092 \
  -e SCHEMA_REGISTRY_KAFKASTORE_GROUP_ID=sr43-group \
  -e SCHEMA_REGISTRY_HEAP_OPTS='-Xmx512m -Xms512m' \
  confluentinc/cp-schema-registry:7.6.1 >/dev/null
for t in $(seq 1 60); do
  if curl --noproxy '*' -fsS http://127.0.0.1:18081/subjects >/dev/null 2>&1; then echo "schema registry ready"; exit 0; fi
  sleep 1
done
echo "schema registry not ready"; docker logs schema-registry43 2>&1 | tail -30; exit 1
