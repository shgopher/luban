#!/bin/bash
# Kafka 演示：回放、位点、保留策略。整段跑完大约 1 分钟。
# 前提：./up.sh 已跑过（容器 luban438-kafka，宿主端口 19593）。
set -euo pipefail

K() { docker exec luban438-kafka /opt/kafka/bin/"$@"; }
B="127.0.0.1:19593"

echo "=== 1) 建 topic：6 分区 1 副本 ==="
K kafka-topics.sh --bootstrap-server $B --create --topic orders-438 \
  --partitions 6 --replication-factor 1
K kafka-topics.sh --bootstrap-server $B --describe --topic orders-438

echo
echo "=== 2) 造 10 条订单消息 ==="
printf 'k1,order-1\nk2,order-2\nk3,order-3\nk4,order-4\nk5,order-5\nk6,order-6\nk7,order-7\nk8,order-8\nk9,order-9\nk10,order-10\n' \
  | docker exec -i luban438-kafka /opt/kafka/bin/kafka-console-producer.sh \
      --bootstrap-server $B --topic orders-438 \
      --property parse.key=true --property key.separator=,

echo
echo "=== 3) 组 A 从头读一遍 ==="
K kafka-console-consumer.sh --bootstrap-server $B --topic orders-438 \
  --group g-a-438 --from-beginning --max-messages 10 --property print.key=true

echo
echo "=== 4) 组 B（新组名）也从头读：同一批历史再读一遍，这就是回放 ==="
K kafka-console-consumer.sh --bootstrap-server $B --topic orders-438 \
  --group g-b-438 --from-beginning --max-messages 10 --property print.key=true

echo
echo "=== 5) 两组位点（存在 broker 端，谁读到了哪一行都记着） ==="
K kafka-consumer-groups.sh --bootstrap-server $B --describe --group g-a-438
K kafka-consumer-groups.sh --bootstrap-server $B --describe --group g-b-438

echo
echo "=== 6) 组 A 再跑一次（不从头）：位点已提交，一条都不重读 ==="
K kafka-console-consumer.sh --bootstrap-server $B --topic orders-438 \
  --group g-a-438 --timeout-ms 5000

echo
echo "=== 7) 把组 A 位点重置到最早，再读：又能全部重读一遍 ==="
K kafka-consumer-groups.sh --bootstrap-server $B --group g-a-438 \
  --topic orders-438 --reset-offsets --to-earliest --execute
K kafka-console-consumer.sh --bootstrap-server $B --topic orders-438 \
  --group g-a-438 --max-messages 10

echo
echo "=== 8) 可退：删 topic ==="
K kafka-topics.sh --bootstrap-server $B --delete --topic orders-438
K kafka-topics.sh --bootstrap-server $B --list | grep orders-438 || echo "orders-438 已删除"
