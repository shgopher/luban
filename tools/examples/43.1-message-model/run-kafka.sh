#!/usr/bin/env bash
# 43.1 消息模型：Kafka 4.3.2 单节点复跑脚本。
# 前置：KRaft 单节点已在 127.0.0.1:9092 启动（见 README）。
# 每次跑都建新 topic + 新消费组，避免历史位点与删除重建的元数据竞态。
set -euo pipefail
cd "$(dirname "$0")"

KAFKA_HOME="${KAFKA_HOME:-$(cd ../../.. && pwd)/.cache/43.1/kafka_2.13-4.3.2}"
KB="$KAFKA_HOME/bin"
BS=127.0.0.1:9092
export GOMODCACHE="${GOMODCACHE:-$(cd ../../.. && pwd)/.cache/go-mod}"
export GOCACHE="${GOCACHE:-$(cd ../../.. && pwd)/.cache/go-build}"
export GOFLAGS=-mod=mod

new_topic() {
  local t="orders-$1-$(date +%H%M%S)"
  "$KB/kafka-topics.sh" --bootstrap-server $BS \
    --create --topic "$t" --partitions 6 --replication-factor 1 >/dev/null
  sleep 2   # 等 KRaft 元数据把 leader 同步到刚建的 topic
  echo "$t"
}

echo "=== 1. 同组两个消费者（点对点） ==="
T=$(new_topic p2p)
G="g-p2p-$(date +%H%M%S)"; go run ./kafka -mode p2p -topic "$T" -group "$G" 2>&1 | grep -v Created
echo "--- 组内位点 ---"
"$KB/kafka-consumer-groups.sh" --bootstrap-server $BS --describe --group "$G"

echo
echo "=== 2. 两个消费组（发布订阅） ==="
T=$(new_topic pubsub)
go run ./kafka -mode pubsub -topic "$T" -group "g-pubsub" 2>&1 | grep -v Created

echo
echo "=== 3. 处理完不提交就退出（至少一次 → 重复） ==="
T=$(new_topic dup)
go run ./kafka -mode produce -topic "$T" >/dev/null
G="g-dup-$(date +%H%M%S)"
go run ./kafka -mode dup -topic "$T" -group "$G"
G="g-dup-$(date +%H%M%S)"
go run ./kafka -mode dup -topic "$T" -group "$G"
echo "--- broker 视角：这个组一条位点都没有 ---"
"$KB/kafka-consumer-groups.sh" --bootstrap-server $BS --describe --group "$G" --state

echo
echo "=== 4. acks=all 遇上 min.insync.replicas=2（副本数 1） ==="
T=$(new_topic isr)
go run ./kafka -mode isr -topic "$T" 2>&1 | grep -v Created

echo
echo "=== 5. LAG 从 20 到 0 ==="
T=$(new_topic lag)
L="g-lag-$(date +%H%M%S)"
go run ./kafka -mode produce -topic "$T" >/dev/null
"$KB/kafka-console-consumer.sh" --bootstrap-server $BS --topic "$T" \
  --group "$L" --from-beginning --max-messages 10 >/dev/null 2>&1 || true
"$KB/kafka-consumer-groups.sh" --bootstrap-server $BS --describe --group "$L"
"$KB/kafka-console-consumer.sh" --bootstrap-server $BS --topic "$T" \
  --group "$L" --max-messages 20 >/dev/null 2>&1 || true
"$KB/kafka-consumer-groups.sh" --bootstrap-server $BS --describe --group "$L"
