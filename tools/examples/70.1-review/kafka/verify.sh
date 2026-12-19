#!/usr/bin/env bash
# Kafka 3.7.0（本地 Docker，KRaft 单节点）验证：同一 content_id 的回调重复投递后，消费端会读到两条。
# 这只是消息层的「至少一次」证据；业务幂等由 MySQL 唯一键 + 条件更新兜底（见 prod/verify.sh）。
set -uo pipefail
KC="${KAFKA_CT:-luban701-kafka}"
PORT="${KAFKA_PORT:-19071}"
CPORT="${KAFKA_CTRL_PORT:-19072}"
TOPIC="audit-callback"

docker rm -f "$KC" >/dev/null 2>&1 || true
docker run -d --rm --name "$KC" \
  -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
  -e KAFKA_LISTENERS=PLAINTEXT://:$PORT,CONTROLLER://:$CPORT \
  -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://127.0.0.1:$PORT \
  -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
  -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
  -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@127.0.0.1:$CPORT \
  -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
  -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
  -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 \
  apache/kafka:3.7.0 >/dev/null

K() { docker exec "$KC" "/opt/kafka/bin/$1" --bootstrap-server "127.0.0.1:$PORT" "${@:2}"; }
echo -n "等待 Kafka 就绪"
for i in $(seq 1 60); do
  if K kafka-topics.sh --list >/dev/null 2>&1; then echo "（${i}s）"; break; fi
  echo -n "."; sleep 1
done

K kafka-topics.sh --create --topic "$TOPIC" --partitions 1 --replication-factor 1 >/dev/null 2>&1 || true
echo "镜像: $(docker image inspect apache/kafka:3.7.0 --format '{{.Id}}' | cut -c1-19)  分区: $(K kafka-topics.sh --describe --topic "$TOPIC" | grep -o 'PartitionCount: [0-9]*' | head -1)"
echo "--- 生产两条同 key 消息（模拟回调重投）---"
printf '1:{"audit_id":"m-1","content_id":1,"result":"machine_pass"}\n1:{"audit_id":"m-1","content_id":1,"result":"machine_pass"}\n' \
  | docker exec -i "$KC" /opt/kafka/bin/kafka-console-producer.sh \
      --bootstrap-server "127.0.0.1:$PORT" --topic "$TOPIC" --property parse.key=true --property key.separator=:
echo "--- 从最早位点消费（同一 key 落同一分区，出现两条相同回调）---"
docker exec "$KC" /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server "127.0.0.1:$PORT" --topic "$TOPIC" --from-beginning \
  --max-messages 2 --timeout-ms 15000 --property print.key=true 2>/dev/null
docker rm -f "$KC" >/dev/null 2>&1 || true
