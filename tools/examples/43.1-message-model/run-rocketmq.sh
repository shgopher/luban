#!/usr/bin/env bash
# 43.1 消息模型：RocketMQ 5.4.0 单机复跑脚本。
# 前置：nameserver 127.0.0.1:9876、broker 127.0.0.1:10911 已启动（见 README）。
set -euo pipefail
cd "$(dirname "$0")"

RMQ_HOME="${RMQ_HOME:-$(cd ../../.. && pwd)/.cache/43.1/rocketmq-all-5.4.0-bin-release}"
export ROCKETMQ_HOME="$RMQ_HOME"
export JAVA_HOME="${JAVA_HOME:-/Users/shgopher/Library/Java/JavaVirtualMachines/jbr-21.0.11/Contents/Home}"
export JAVA_OPT_EXT="-Xms256m -Xmx256m"
export GOMODCACHE="${GOMODCACHE:-$(cd ../../.. && pwd)/.cache/go-mod}"
export GOCACHE="${GOCACHE:-$(cd ../../.. && pwd)/.cache/go-build}"
export GOFLAGS=-mod=mod
ADMIN="$RMQ_HOME/bin/mqadmin"
NS=127.0.0.1:9876
BROKER=127.0.0.1:10911

reset_topic() {
  "$ADMIN" deleteTopic -n $NS -c DefaultCluster -t OrderEvents >/dev/null 2>&1 || true
  sleep 1
  "$ADMIN" updateTopic -n $NS -b $BROKER -t OrderEvents -r 4 -w 4 2>&1 | grep -v INFO || true
}

echo "=== 1. 集群消费：同组两个消费者（点对点） ==="
reset_topic
C_GROUP="GID_cluster_$(date +%H%M%S)"
go run ./rocketmq -mode cluster -group "$C_GROUP" -n 20 2>&1 | grep -vE "level=(info|warning)"
echo "--- broker 视角：每个队列的消费进度 ---"
"$ADMIN" consumerProgress -n $NS -g "$C_GROUP" 2>&1 | grep -v INFO | tail -8

echo
echo "=== 2. 广播消费：同组两个消费者（发布订阅） ==="
reset_topic
B_GROUP="GID_broadcast_$(date +%H%M%S)"
go run ./rocketmq -mode broadcast -group "$B_GROUP" -n 20 2>&1 | grep -vE "level=(info|warning)"
echo "--- broker 视角：广播组不在 broker 存位点 ---"
"$ADMIN" consumerProgress -n $NS -g "$B_GROUP" 2>&1 | grep -v INFO | tail -6
