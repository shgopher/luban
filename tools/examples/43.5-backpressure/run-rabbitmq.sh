#!/usr/bin/env bash
# 43.5 积压与背压：RabbitMQ 3.13 上的对照组（推模式 + prefetch）。
#
# 前置（脚本会自动起容器）：
#   docker run -d --name luban435-rmq -p 5672:5672 \
#     -e RABBITMQ_DEFAULT_USER=luban -e RABBITMQ_DEFAULT_PASS=luban \
#     rabbitmq:3.13-alpine
#
# 输入一样：一个队列、3 万条消息、每条处理 5 毫秒、第 12 秒 SIGKILL 硬杀。
# 只改一个参数：prefetch 0（不限）vs 50。
set -uo pipefail
cd "$(dirname "$0")"
export GOFLAGS=-mod=mod

CT=luban435-rmq
Q=q-bp-$(date +%H%M%S)
N=30000

if ! docker ps --format '{{.Names}}' | grep -qx "$CT"; then
  docker run -d --name "$CT" -p 5672:5672 \
    -e RABBITMQ_DEFAULT_USER=luban -e RABBITMQ_DEFAULT_PASS=luban \
    rabbitmq:3.13-alpine >/dev/null
  echo "等 broker 起来……"; sleep 12
fi
RMQ() { docker exec "$CT" rabbitmqctl "$@" 2>/dev/null; }
RMQV() { docker exec "$CT" sh -c 'rabbitmqctl -q status 2>/dev/null | grep -i "RabbitMQ version"'; }

echo "== 环境 =="
RMQV
go version
grep rabbitmq go.mod

run_one() {
  local pf=$1
  echo
  echo "== prefetch=$pf =="
  RMQ purge_queue "$Q" >/dev/null
  go run ./rabbitmq -mode produce -queue "$Q" -n "$N"
  RMQ list_queues name messages_ready messages_unacknowledged | grep -E "^(name|$Q)"

  go run ./rabbitmq -mode consume -queue "$Q" -prefetch "$pf" -proc 5 -kill-after 12s &
  local pid=$!
  sleep 8
  echo "--- 跑到第 8 秒，broker 侧看到的队列状态 ---"
  RMQ list_queues name messages_ready messages_unacknowledged | grep -E "^(name|$Q)"
  wait $pid
  echo "--- 进程被硬杀之后（未 ack 的全部回到 ready）---"
  RMQ list_queues name messages messages_ready messages_unacknowledged | grep -E "^(name|$Q)"
}

run_one 0
run_one 50

echo
echo "--- 收尾：清队列 ---"
RMQ delete_queue "$Q" >/dev/null
RMQ list_queues name messages | grep -E "^(name|$Q)" || echo "队列已删除"
