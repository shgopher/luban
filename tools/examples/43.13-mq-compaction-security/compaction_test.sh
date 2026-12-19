#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
K="docker exec -i kafka-compact /opt/kafka/bin"
B=localhost:19092
consume() {
  $K/kafka-console-consumer.sh --bootstrap-server $B --topic users-compact --from-beginning --timeout-ms 2500 \
    --property print.key=true --property print.value=true 2>/dev/null || true
}
echo "=== Kafka 4.3.2 日志压缩（cleanup.policy=compact） ==="
$K/kafka-topics.sh --bootstrap-server $B --delete --topic users-compact >/dev/null 2>&1 || true
sleep 2
$K/kafka-topics.sh --bootstrap-server $B --create --topic users-compact --partitions 1 --replication-factor 1 \
  --config cleanup.policy=compact --config segment.bytes=1048576 --config segment.ms=1000 --config segment.jitter.ms=0 \
  --config min.cleanable.dirty.ratio=0.01 --config min.compaction.lag.ms=0 --config max.compaction.lag.ms=1000 \
  --config delete.retention.ms=100
printf 'k1:v1\nk1:v2\nk2:a\nk2:b\nk3:DEL\nk3:NULL\n' | $K/kafka-console-producer.sh --bootstrap-server $B --topic users-compact \
  --property parse.key=true --property key.separator=: --property null.marker=NULL 2>/dev/null
echo "--- 清理前（6 条：k1 两次、k2 两次、k3 删除标记） ---"
consume
sleep 2
printf 'roll:tick\n' | $K/kafka-console-producer.sh --bootstrap-server $B --topic users-compact \
  --property parse.key=true --property key.separator=: 2>/dev/null
sleep 8
echo "--- 第一轮清理后（k1/k2 只保留最新，k3 墓碑仍在，新段 roll:tick） ---"
consume
sleep 2
printf 'roll:tick2\n' | $K/kafka-console-producer.sh --bootstrap-server $B --topic users-compact \
  --property parse.key=true --property key.separator=: 2>/dev/null
sleep 8
echo "--- 第二轮清理后（墓碑超过 delete.retention.ms 被移除） ---"
consume
echo "--- 分区日志段大小 ---"
docker exec kafka-compact bash -c 'ls -lh /tmp/kafka-logs/users-compact-0/*.log'
