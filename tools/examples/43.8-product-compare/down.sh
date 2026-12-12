#!/bin/bash
# 收尾：删演示容器与 topic（保留 RocketMQ——它与 43.7 共用）
set -uo pipefail

docker exec luban438-kafka /opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server 127.0.0.1:19593 --delete --topic orders-438 2>/dev/null
docker exec luban438-kafka /opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server 127.0.0.1:19593 --delete --topic bench-438 2>/dev/null

docker rm -f luban438-kafka luban438-rabbit luban438-nats 2>/dev/null

# 把 broker 的回查间隔恢复默认 30 秒
docker exec rmq437-broker /home/rocketmq/rocketmq-5.3.1/bin/mqadmin updateBrokerConfig \
  -n rmq437-ns:9876 -c DefaultCluster -k transactionCheckInterval -v 30000 >/dev/null 2>&1

echo "演示环境已清理"
