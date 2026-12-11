#!/usr/bin/env bash
# 43.9 生产版：RocketMQ 的 CommitLog 混写 + ConsumeQueue 20 字节定长项
#
# 依赖：apache/rocketmq:5.3.1 的 nameserver + broker 容器（本机已起 luban439-ns / luban439-broker）。
# 复现：先按 README 里的 docker run 起好两个容器，再跑本脚本。
#
# 用法：
#   ./run-rocketmq.sh all      全流程（建主题 → 发消息 → 解码 CommitLog → 解码 ConsumeQueue）
#   ./run-rocketmq.sh commit   只看 CommitLog 混写
#   ./run-rocketmq.sh cq       只看 ConsumeQueue N×20 定位
set -euo pipefail

NS=luban439-ns
BROKER=luban439-broker
BIN=/home/rocketmq/rocketmq-5.3.1/bin
INSPECT=/tmp/43.9-rmq-inspect

# 把 store 数据拷出来，供本机 Go 工具解码（容器内没有 Go 环境）
copy_out() {
  rm -rf "$INSPECT" && mkdir -p "$INSPECT"
  docker exec "$BROKER" head -c 2097152 /home/rocketmq/store/commitlog/00000000000000000000 > "$INSPECT/commitlog.bin"
  docker exec "$BROKER" head -c 2048 /home/rocketmq/store/consumequeue/st-orders/1/00000000000000000000 > "$INSPECT/cq-orders.bin" 2>/dev/null || true
  docker exec "$BROKER" head -c 2048 /home/rocketmq/store/consumequeue/st-pay/0/00000000000000000000 > "$INSPECT/cq-pay.bin" 2>/dev/null || true
}

make_topics() {
  docker exec "$BROKER" "$BIN/mqadmin" updateTopic -n "$NS:9876" -c DefaultCluster -t st-orders -r 2 -w 2 >/dev/null 2>&1 || true
  docker exec "$BROKER" "$BIN/mqadmin" updateTopic -n "$NS:9876" -c DefaultCluster -t st-pay -r 2 -w 2 >/dev/null 2>&1 || true
}

send() {
  # 交替发消息：让两个主题的消息在 CommitLog 里交叉混写
  for i in 1 2 3 4 5 6; do
    docker exec "$BROKER" "$BIN/mqadmin" sendMessage -n "$NS:9876" -t st-orders -p "order-body-$i-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" >/dev/null 2>&1
    docker exec "$BROKER" "$BIN/mqadmin" sendMessage -n "$NS:9876" -t st-pay -p "pay-body-$i-yyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyy" >/dev/null 2>&1
  done
}

step_commit() {
  echo "=== [1] CommitLog 全校混写：两个主题的消息交叉贴进同一个文件 ==="
  echo "（store 目录里 commitlog 只有一组文件，不分主题/队列）"
  docker exec "$BROKER" ls -l /home/rocketmq/store/commitlog/ | grep -v '^total'
  echo
  copy_out
  echo "用 Go 工具按 RocketMQ 88 字节头逐条解出前 8 条："
  go run ./rocketmqinspect -mode commitlog -file "$INSPECT/commitlog.bin" -n 8
  echo
  echo "注意「物理位置」列：order-body-1=0、pay-body-1=267、order-body-2=527……严格交叉。"
}

step_cq() {
  echo "=== [2] ConsumeQueue 20 字节定长项：N×20 一步定位 ==="
  copy_out
  echo "--- st-orders/1 的 ConsumeQueue（每项 20 字节 = 8B 偏移 + 4B 长度 + 8B tag）---"
  go run ./rocketmqinspect -mode cq -cq "$INSPECT/cq-orders.bin" -file "$INSPECT/commitlog.bin" -n 4
  echo
  echo "--- st-pay/0 的 ConsumeQueue（这个队列只分到 1 条消息，所以只有第 0 条有效）---"
  go run ./rocketmqinspect -mode cq -cq "$INSPECT/cq-pay.bin" -file "$INSPECT/commitlog.bin" -n 1
  echo
  echo "第 0 条索引在位置 0，第 1 条在位置 20，第 2 条在位置 40……每条索引位置 = N×20，零扫描。"
}

case "${1:-all}" in
  all)    make_topics; send; step_commit; echo; step_cq ;;
  commit) make_topics; send; step_commit ;;
  cq)     step_cq ;;
  *) echo "用法: $0 {all|commit|cq}"; exit 1 ;;
esac
