#!/bin/bash
# 43.0 退场：删本节演示用的 topic → 停并删容器
# 注意：只删本节建的 topic；__consumer_offsets 是系统 topic，别删。
set -e
B=localhost:9092
BIN=/opt/kafka/bin

echo "--- 删演示 topic（顺序执行；删除是异步的，删完立刻 list 可能还看到，稍等即可）---"
for t in orders demo-offset route-demo route2-demo split-demo; do
  docker exec kafka $BIN/kafka-topics.sh --bootstrap-server $B --delete --topic $t || true
done

echo "--- 剩余 topic（应该只剩 __consumer_offsets）---"
docker exec kafka $BIN/kafka-topics.sh --bootstrap-server $B --list

echo "--- 停并删容器 ---"
docker stop kafka
docker rm kafka

echo "--- 端口确认 ---"
ss -ltn | grep 9092 || echo "9092 已释放"
