#!/bin/bash
# 回查闭环（官方 Java 客户端）。编译运行都在本机做，jar 从 apache/rocketmq:5.3.1 镜像拷出。
set -euo pipefail
cd "$(dirname "$0")"

JARS=../../.cache/rmq-lib
if [ ! -d "$JARS" ]; then
  echo "第一次运行：从 broker 容器拷出 lib/*.jar（约 91MB）"
  mkdir -p ../../.cache
  docker cp rmq437-broker:/home/rocketmq/rocketmq-5.3.1/lib "$JARS"
fi

# 回查间隔临时调成 5 秒（默认 30 秒，重启失效），运行完由 down.sh 恢复
docker exec rmq437-broker /home/rocketmq/rocketmq-5.3.1/bin/mqadmin updateBrokerConfig \
  -n rmq437-ns:9876 -c DefaultCluster -k transactionCheckInterval -v 5000 >/dev/null 2>&1

javac -cp "$JARS/*" -d . TxDemo.java
java -Xmx512m -cp "$JARS/*:." TxDemo
